"use client";

import { CircleQuestionMark } from "lucide-react";
import { usePathname } from "next/navigation";
import { useState } from "react";

import { Dialog, DialogActions } from "@/components/ui";
import { t } from "@/lib/language";

import { officeHelp } from "./office";
import { everydayHelp } from "./everyday";

/** The steps of one screen, each in a sentence or two. */
export type Help = Record<string, () => string[]>;

/** What the screen at `path` needs explained. A record has the help of its list. */
export function helpFor(path: string): string[] | undefined {
  const all: Help = { ...everydayHelp, ...officeHelp };
  const href = Object.keys(all)
    .filter((one) => path === one || path.startsWith(`${one}/`))
    .sort((a, b) => b.length - a.length)[0];
  return href === undefined ? undefined : all[href]!();
}

/** "How does this work?", on the screens that have an answer. */
export function HelpButton({ compact = false }: { compact?: boolean }) {
  const path = usePathname();
  const [openAt, setOpenAt] = useState<string>();
  const steps = helpFor(path);
  if (!steps) return null;
  const words = t("How does this work?");
  return (
    <>
      <button
        type="button"
        aria-label={compact ? words : undefined}
        onClick={() => setOpenAt(path)}
        className={
          compact
            ? "grid size-11 shrink-0 place-items-center rounded-lg hover:bg-accent"
            : "flex min-h-10 shrink-0 items-center gap-2 rounded-lg px-3 font-medium hover:bg-accent"
        }
      >
        <CircleQuestionMark aria-hidden className={compact ? "size-5" : "size-4.5"} />
        {!compact && words}
      </button>
      {openAt === path && (
        <Dialog title={words} light onClose={() => setOpenAt(undefined)}>
          <ul className="list-disc space-y-3 pl-5">
            {steps.map((step) => (
              <li key={step}>{step}</li>
            ))}
          </ul>
          <DialogActions onCancel={() => setOpenAt(undefined)} cancel={t("Close")} />
        </Dialog>
      )}
    </>
  );
}
