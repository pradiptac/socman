"use client";

import { QRCodeSVG } from "qrcode.react";

import { buttonLook } from "@/components/ui";
import type { UPI } from "@/lib/api/client";
import { t, tx } from "@/lib/language";

/** The society's own address as a code to scan. The money goes straight to its bank account. */
export function PayByUPI({ upi, amount }: { upi: UPI; amount: string }) {
  return (
    <div className="mt-8 flex flex-wrap items-start gap-6">
      <QRCodeSVG
        value={upi.link}
        size={176}
        marginSize={2}
        title={t("QR code to pay {amount} by UPI", { amount })}
        className="shrink-0 rounded-md border border-border"
      />
      <div className="max-w-sm min-w-0 flex-1 basis-56 space-y-3">
        <h2 className="text-lg">{t("Pay by UPI")}</h2>
        <p>
          {tx(
            "Scan the code with any UPI app. {amount} goes to <1>{name}</1>, {id}.",
            { amount, name: upi.name, id: upi.id },
            { 1: (inner) => <span className="font-semibold">{inner}</span> },
          )}
        </p>
        <p className="text-sm text-muted-foreground">
          {t("Check the name in your app before you pay. Then report the payment here.")}
        </p>
        <p className="print:hidden">
          <a href={upi.link} className={buttonLook("secondary")}>
            {t("Open a UPI app on this phone")}
          </a>
        </p>
      </div>
    </div>
  );
}
