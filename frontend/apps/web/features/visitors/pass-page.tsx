"use client";

import { QRCodeSVG } from "qrcode.react";
import { useSyncExternalStore } from "react";

import { Notice } from "@/components/ui";

const follow = (changed: () => void) => {
  window.addEventListener("hashchange", changed);
  return () => window.removeEventListener("hashchange", changed);
};

/** What a visitor opens. The code comes after the # of the address, which browsers send to nobody. */
export function PassPage() {
  const token = useSyncExternalStore<string | null>(
    follow,
    () => window.location.hash.slice(1),
    () => null,
  );
  if (token === null) return null;
  if (!/^[\w-]{20,100}$/.test(token)) {
    return <Notice tone="error">This link is not complete. Ask for it again.</Notice>;
  }
  return (
    <div className="space-y-4 text-center">
      <h1>Show this at the gate</h1>
      <QRCodeSVG
        value={token}
        size={260}
        marginSize={2}
        title="QR code for the gate"
        className="mx-auto h-auto max-w-full"
      />
      <p className="text-muted-foreground">
        Whoever has this code can come in as you. Do not pass it on. When you leave, show it again.
      </p>
    </div>
  );
}
