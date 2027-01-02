"use client";

import { QRCodeSVG } from "qrcode.react";

import { Notice } from "@/components/ui";
import { t } from "@/lib/language";

import { isToken, useFragment } from "./fragment";

/** What a visitor opens. The code comes after the # of the address, which browsers send to nobody. */
export function PassPage() {
  const token = useFragment();
  if (token === null) return null;
  if (!isToken(token)) {
    return <Notice tone="error">{t("This link is not complete. Ask for it again.")}</Notice>;
  }
  return (
    <div className="space-y-4 text-center">
      <h1>{t("Show this at the gate")}</h1>
      <QRCodeSVG
        value={token}
        size={260}
        marginSize={2}
        title={t("QR code for the gate")}
        className="mx-auto h-auto max-w-full"
      />
      <p className="text-muted-foreground">
        {t(
          "Whoever has this code can come in as you. Do not pass it on. When you leave, show it again.",
        )}
      </p>
    </div>
  );
}
