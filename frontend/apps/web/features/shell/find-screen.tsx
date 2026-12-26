"use client";

import { Search } from "lucide-react";
import dynamic from "next/dynamic";
import { useEffect, useState } from "react";

import type { Me } from "@/lib/api/client";
import { t } from "@/lib/language";

const Finder = dynamic(() => import("./finder").then((module) => module.Finder));

export function FindScreen({ me, compact = false }: { me: Me; compact?: boolean }) {
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (compact) return; // Only one of the two may answer to the keys.
    const press = (event: KeyboardEvent) => {
      if (event.key.toLowerCase() !== "k" || !(event.ctrlKey || event.metaKey)) return;
      event.preventDefault();
      // Not over a form that somebody is filling in.
      if (!document.querySelector("dialog[open]")) setOpen(true);
    };
    window.addEventListener("keydown", press);
    return () => window.removeEventListener("keydown", press);
  }, [compact]);
  return (
    <>
      {compact ? (
        <button
          type="button"
          aria-label={t("Find a screen")}
          onClick={() => setOpen(true)}
          className="grid size-11 shrink-0 place-items-center rounded-lg hover:bg-accent"
        >
          <Search aria-hidden className="size-5" />
        </button>
      ) : (
        <button
          type="button"
          onClick={() => setOpen(true)}
          className="flex min-h-10 w-full items-center gap-2.5 rounded-lg border border-border bg-background px-3 text-left text-muted-foreground hover:border-input"
        >
          <Search aria-hidden className="size-4.5" />
          <span className="flex-1">{t("Find a screen")}</span>
          <kbd
            aria-hidden
            className="rounded border border-border bg-card px-1.5 font-sans text-xs leading-5"
          >
            {t("Ctrl K")}
          </kbd>
        </button>
      )}
      {open && <Finder me={me} onClose={() => setOpen(false)} />}
    </>
  );
}
