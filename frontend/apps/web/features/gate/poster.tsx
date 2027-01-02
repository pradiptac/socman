"use client";

import { QRCodeSVG } from "qrcode.react";

import { Button, Notice } from "@/components/ui";
import type { Gate } from "@/lib/api/client";
import { canPrint, print } from "@/lib/app";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

/** Nobody knows which language a visitor reads, so the sheet has all of them. */
const lines: [string, string][] = [
  ["en", "Visiting somebody? Scan this and ask the home."],
  ["hi", "किसी से मिलने आए हैं? इसे स्कैन करें और घर से पूछें।"],
  ["kn", "ಯಾರನ್ನಾದರೂ ಭೇಟಿಯಾಗಲು ಬಂದಿದ್ದೀರಾ? ಇದನ್ನು ಸ್ಕ್ಯಾನ್ ಮಾಡಿ ಮನೆಯವರನ್ನು ಕೇಳಿ."],
  ["mr", "कोणाला भेटायला आला आहात? हे स्कॅन करा आणि घरच्यांना विचारा."],
];

/** The sheet with the code that hangs at a gate. */
export function Poster({ gate, token, onBack }: { gate: Gate; token: string; onBack: () => void }) {
  const { me } = useCurrent();
  return (
    <>
      <div className="mb-6 space-y-4 print:hidden">
        <div className="flex flex-wrap gap-3">
          <Button onClick={onBack}>{t("Back to the gates")}</Button>
          {canPrint() && (
            <Button variant="primary" onClick={print}>
              {t("Print the code")}
            </Button>
          )}
        </div>
        <Notice tone="warning">
          {t(
            "This code is shown only until you leave this page. Put it up where visitors stand and the guard sees them.",
          )}
        </Notice>
      </div>
      <div className="mx-auto max-w-xl rounded-lg border border-border bg-card p-8 text-center print:border-0">
        <h1>{me.context.society_name}</h1>
        <p className="text-xl">{gate.name}</p>
        <QRCodeSVG
          value={`${window.location.origin}/ask#${token}`}
          size={320}
          marginSize={2}
          title={t("QR code for visitors at {name}", { name: gate.name })}
          className="mx-auto my-6 h-auto max-w-full"
        />
        {lines.map(([lang, words]) => (
          <p key={lang} lang={lang} className="mt-3 text-lg font-medium">
            {words}
          </p>
        ))}
      </div>
    </>
  );
}
