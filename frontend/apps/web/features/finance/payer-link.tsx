"use client";

import { Copy, Share2 } from "lucide-react";
import { useState } from "react";

import { ActionDialog, Done } from "@/components/forms";
import { Button, Dialog, DialogActions, Panel, Section } from "@/components/ui";
import { api, call, type Payer } from "@/lib/api/client";
import { formatDate, formatDateTime } from "@/lib/format";
import { t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";

/** Lets a shop see and print its own bills without a login. The link itself is shown only when it is made. */
export function PayerLink({ payer, changes }: { payer: Payer; changes: boolean }) {
  const { open, done, show, close, finish } = useDialogs<
    { name: "make" } | { name: "stop" } | { name: "link"; address: string }
  >();
  const { link } = payer;
  return (
    <Section title={t("Their bills online")}>
      <Done message={done} />
      <Panel className="space-y-4 p-6">
        {link ? (
          <p>
            {t("A link works until {until}. {name} made it on {made}.", {
              until: formatDate(link.expires_at),
              name: link.created_by,
              made: formatDate(link.created_at),
            })}{" "}
            {link.last_opened_at
              ? t("It was last opened on {when}.", { when: formatDateTime(link.last_opened_at) })
              : t("Nobody has opened it yet.")}
          </p>
        ) : (
          <p>
            {t(
              "With a link, {name} can see and print these bills without a login. It works for 90 days and shows nothing else.",
              { name: payer.name },
            )}
          </p>
        )}
        {changes && (
          <div className="flex flex-wrap gap-3">
            <Button onClick={() => show({ name: "make" })}>
              {link ? t("Make a new link") : t("Make a link")}
            </Button>
            {link && (
              <Button variant="danger" onClick={() => show({ name: "stop" })}>
                {t("Stop the link")}
              </Button>
            )}
          </div>
        )}
      </Panel>
      {open?.name === "make" && (
        <ActionDialog
          title={t("Make a link for {name}?", { name: payer.name })}
          confirm={t("Make the link")}
          onClose={close}
          onSave={async () => {
            const { data } = await call(
              api.POST("/payers/{payerId}/link", { params: { path: { payerId: payer.id } } }),
            );
            await finish(t("The link was made."), {
              name: "link",
              address: `${window.location.origin}/shop-bills#${data.token}`,
            });
          }}
        >
          <p>
            {t(
              "Whoever has the link sees all bills of this payer that were sent, so give it only to them.",
            )}
          </p>
          {link && <p>{t("The link that they have now stops working.")}</p>}
        </ActionDialog>
      )}
      {open?.name === "link" && (
        <ShowLink address={open.address} name={payer.name} onClose={close} />
      )}
      {open?.name === "stop" && (
        <ActionDialog
          title={t("Stop the link?")}
          confirm={t("Stop the link")}
          tone="danger"
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/payers/{payerId}/link/stop", { params: { path: { payerId: payer.id } } }),
            );
            await finish(t("The link no longer works."));
          }}
        >
          <p>{t("It stops at once. You can make a new one at any time.")}</p>
        </ActionDialog>
      )}
    </Section>
  );
}

function ShowLink({
  address,
  name,
  onClose,
}: {
  address: string;
  name: string;
  onClose: () => void;
}) {
  const [copied, setCopied] = useState(false);
  const shares = typeof navigator !== "undefined" && "share" in navigator;
  return (
    <Dialog title={t("The link for {name}", { name })} onClose={onClose}>
      <div className="space-y-4">
        <p>{t("Send it now, for example by email. It is not shown again.")}</p>
        <input
          readOnly
          className="control"
          aria-label={t("Link")}
          value={address}
          onFocus={(event) => event.target.select()}
        />
        <p role="status">{copied && t("Copied.")}</p>
        <DialogActions onCancel={onClose} cancel={t("Close")}>
          {shares && (
            <Button
              onClick={() =>
                void navigator
                  .share({ title: t("Bills for {name}", { name }), url: address })
                  .catch(() => {})
              }
            >
              <Share2 aria-hidden />
              {t("Share")}
            </Button>
          )}
          <Button
            variant="primary"
            onClick={() =>
              void navigator.clipboard.writeText(address).then(
                () => setCopied(true),
                () => {},
              )
            }
          >
            <Copy aria-hidden />
            {t("Copy the link")}
          </Button>
        </DialogActions>
      </div>
    </Dialog>
  );
}
