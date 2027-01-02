"use client";

import { useMutation } from "@tanstack/react-query";
import { QRCodeSVG } from "qrcode.react";
import { useState } from "react";

import { Button, Dialog, Notice } from "@/components/ui";
import type { GateCode } from "@/lib/api/client";
import { appCan, askApp } from "@/lib/app";
import { t, tx } from "@/lib/language";

export const spaced = (digits: string) => digits.replace(/^(\d{3})(\d{3})$/, "$1 $2");

/** Shows a code once. Only its fingerprint is stored, so nobody can look it up later. */
export function CodeDialog({
  code,
  name,
  about,
  onClose,
}: {
  code: Omit<GateCode, never>;
  name: string;
  /** When and where it counts, for the message to the visitor. */
  about: string;
  onClose: () => void;
}) {
  const [copied, setCopied] = useState(false);
  // What follows # stays in the browser: no server sees the code on its way to the visitor.
  const link = `${window.location.origin}${code.daily ? "/pass/today" : "/pass"}#${code.token}`;
  const message = code.daily
    ? t("{about} Open this link on each day of a visit, and show the code at the gate: {link}", {
        about,
        link,
      })
    : t("{about} Show this code at the gate: {link} Or say these digits: {value}", {
        about,
        link,
        value: spaced(code.digits),
      });
  const share = useMutation({
    mutationFn: async () => {
      if (appCan("share")) return askApp("share", { text: message });
      if (navigator.share) return navigator.share({ text: message });
      await navigator.clipboard.writeText(message);
      setCopied(true);
    },
  });
  const stopped =
    share.error && !(share.error instanceof DOMException && share.error.name === "AbortError");
  return (
    <Dialog
      title={code.daily ? t("Link for {name}", { name }) : t("Code for {name}", { name })}
      onClose={onClose}
    >
      <div className="space-y-4">
        <Notice tone="warning">
          {code.daily
            ? t("This link is shown only now. If it gets lost, you can make a new one.")
            : t("This code is shown only now. If it gets lost, you can make a new one.")}
        </Notice>
        {code.daily ? (
          <>
            <p>
              {t(
                "Send it to {name}. Behind it is a new code each day, so an old picture of a code opens nothing.",
                { name },
              )}
            </p>
            <p className="rounded-md bg-muted px-4 py-3 break-all">{link}</p>
          </>
        ) : (
          <div className="flex flex-wrap items-center gap-6">
            <QRCodeSVG
              value={code.token}
              size={208}
              marginSize={2}
              title={t("QR code for {name}", { name })}
              className="rounded-md border border-border"
            />
            <p>
              <span className="block text-sm text-muted-foreground">{t("Or the digits")}</span>
              <span className="text-4xl font-bold tracking-wide">{spaced(code.digits)}</span>
            </p>
          </div>
        )}
        {copied && <Notice>{t("The message was copied. Paste it to {name}.", { name })}</Notice>}
        {stopped && (
          <Notice tone="error">
            {tx(
              "It could not be sent from here. Copy this: <1>{message}</1>",
              { message },
              { 1: (inner) => <span className="break-all">{inner}</span> },
            )}
          </Notice>
        )}
      </div>
      <div className="mt-6 flex flex-wrap justify-end gap-3">
        <Button onClick={onClose}>{t("Done")}</Button>
        <Button variant="primary" busy={share.isPending} onClick={() => share.mutate()}>
          {t("Send to {name}", { name })}
        </Button>
      </div>
    </Dialog>
  );
}
