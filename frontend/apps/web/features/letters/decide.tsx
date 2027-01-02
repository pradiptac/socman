"use client";

import { z } from "zod";

import { Done, FormDialog, Input, ReasonDialog, TextArea } from "@/components/forms";
import { Button, Notice, Panel, Prose } from "@/components/ui";
import { api, call, type Letter } from "@/lib/api/client";
import { optionalDay, text } from "@/lib/forms";
import { formatMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";

/** What the office does with a letter: issue or decline it, and say later that it no longer counts. */
export function Decide({ letter }: { letter: Letter }) {
  const { open, done, show, close, finish } = useDialogs<{
    name: "issue" | "decline" | "cancel";
  }>();
  const params = { path: { letterId: letter.id } };
  const unpaid = (letter.due_minor ?? 0) > 0;
  const unknown = letter.kind === "no_dues" && letter.due_minor === null;
  return (
    <div className="mb-6 max-w-3xl space-y-4">
      <Done message={done} />
      {letter.can_decide && (
        <>
          {letter.kind === "no_dues" && (
            <Notice tone={unpaid || unknown ? "warning" : "info"}>
              {unknown
                ? t("The society keeps no accounts here, so this letter cannot be issued.")
                : unpaid
                  ? t(
                      "{amount} is unpaid for this home. The letter can be issued once it is paid.",
                      {
                        amount: formatMoney(letter.due_minor!, letter.currency!),
                      },
                    )
                  : t("Nothing is unpaid for this home in the accounts of the society.")}{" "}
              {t("Bills of a club are not counted here.")}
            </Notice>
          )}
          {letter.draft && (
            <Panel className="p-6">
              <h2 className="mb-3">{t("What the letter will say")}</h2>
              <Prose>{letter.draft}</Prose>
            </Panel>
          )}
          <div className="flex flex-wrap gap-3">
            <Button
              variant="primary"
              disabled={unpaid || unknown}
              onClick={() => show({ name: "issue" })}
            >
              {t("Issue the letter")}
            </Button>
            <Button onClick={() => show({ name: "decline" })}>{t("Decline")}</Button>
          </div>
        </>
      )}
      {letter.can_cancel && (
        <Button variant="danger" onClick={() => show({ name: "cancel" })}>
          {t("It no longer counts")}
        </Button>
      )}
      {open?.name === "issue" && (
        <FormDialog
          title={t("Issue the letter")}
          schema={z.object({ body: text(12000), valid_until: optionalDay })}
          defaults={{ body: letter.draft ?? "", valid_until: "" }}
          save={t("Issue the letter")}
          onClose={close}
          onSave={async ({ body, valid_until }) => {
            await call(
              api.POST("/letters/{letterId}/issue", {
                params,
                // Words as the society confirmed them are filled in by the server.
                body: {
                  body: body === letter.draft ? null : body,
                  valid_until,
                  wording_version: letter.wording_version!,
                },
              }),
            );
            await finish(t("The letter was issued. The person was told."));
          }}
        >
          {(form) => (
            <>
              <p>
                {t(
                  "It gets the next number. Nobody can change it after that, only say that it no longer counts.",
                )}
              </p>
              <TextArea form={form} name="body" label={t("Text of the letter")} rows={10} />
              <Input
                form={form}
                name="valid_until"
                type="date"
                label={t("Valid until (optional)")}
              />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "decline" && (
        <ReasonDialog
          title={t("Decline this letter?")}
          confirm={t("Decline")}
          onClose={close}
          onSave={async (reason) => {
            await call(api.POST("/letters/{letterId}/decline", { params, body: { reason } }));
            await finish(t("The letter was declined. The person was told why."));
          }}
        >
          <p>{t("The person reads your reason.")}</p>
        </ReasonDialog>
      )}
      {open?.name === "cancel" && (
        <ReasonDialog
          title={t("Say that this letter no longer counts?")}
          confirm={t("It no longer counts")}
          onClose={close}
          onSave={async (reason) => {
            await call(api.POST("/letters/{letterId}/cancel", { params, body: { reason } }));
            await finish(t("Whoever checks this letter now learns that it no longer counts."));
          }}
        >
          <p>
            {t(
              "Printed copies stay with people. Whoever scans the code sees that it no longer counts.",
            )}
          </p>
        </ReasonDialog>
      )}
    </div>
  );
}
