"use client";

import { useMutation } from "@tanstack/react-query";
import { QRCodeSVG } from "qrcode.react";
import { useState } from "react";

import { Button, Dialog, Notice } from "@/components/ui";
import type { GateCode } from "@/lib/api/client";

const spaced = (digits: string) => digits.replace(/^(\d{3})(\d{3})$/, "$1 $2");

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
  const link = `${window.location.origin}/pass#${code.token}`;
  const message = `${about} Show this code at the gate: ${link} Or say these digits: ${spaced(code.digits)}`;
  const share = useMutation({
    mutationFn: async () => {
      if (navigator.share) return navigator.share({ text: message });
      await navigator.clipboard.writeText(message);
      setCopied(true);
    },
  });
  const stopped =
    share.error && !(share.error instanceof DOMException && share.error.name === "AbortError");
  return (
    <Dialog title={`Code for ${name}`} onClose={onClose}>
      <div className="space-y-4">
        <Notice tone="warning">
          This code is shown only now. If it gets lost, you can make a new one.
        </Notice>
        <div className="flex flex-wrap items-center gap-6">
          <QRCodeSVG
            value={code.token}
            size={208}
            marginSize={2}
            title={`QR code for ${name}`}
            className="rounded-md border border-border"
          />
          <p>
            <span className="block text-sm text-muted-foreground">Or the digits</span>
            <span className="text-4xl font-bold tracking-wide">{spaced(code.digits)}</span>
          </p>
        </div>
        {copied && <Notice>The message was copied. Paste it to {name}.</Notice>}
        {stopped && (
          <Notice tone="error">
            It could not be sent from here. Copy this: <span className="break-all">{message}</span>
          </Notice>
        )}
      </div>
      <div className="mt-6 flex flex-wrap justify-end gap-3">
        <Button onClick={onClose}>Done</Button>
        <Button variant="primary" busy={share.isPending} onClick={() => share.mutate()}>
          Send to {name}
        </Button>
      </div>
    </Dialog>
  );
}
