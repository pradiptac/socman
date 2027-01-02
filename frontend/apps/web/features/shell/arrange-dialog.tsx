"use client";

import { useMutation } from "@tanstack/react-query";
import { ArrowDown, ArrowUp } from "lucide-react";
import { useState } from "react";

import { Button, Dialog, DialogActions, FormError } from "@/components/ui";
import { api, call, errorMessage } from "@/lib/api/client";
import { t } from "@/lib/language";

type Row = { name: string; title: string; stays?: boolean; shown: boolean; usual: number };

/** What stands first on Home, and what is not shown. */
export function ArrangeDialog({
  rows: before,
  onClose,
  onDone,
}: {
  rows: Row[];
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const [rows, setRows] = useState(before);
  const save = useMutation({
    mutationFn: async (next: Row[]) => {
      await call(
        api.PUT("/me/home", {
          body: {
            parts: next.map((row) => row.name),
            hidden: next.filter((row) => !row.shown).map((row) => row.name),
          },
        }),
      );
      await onDone(t("Your page was arranged."));
    },
  });
  const move = (from: number, to: number) => {
    const next = [...rows];
    next.splice(to, 0, ...next.splice(from, 1));
    setRows(next);
  };
  return (
    <Dialog title={t("Arrange this page")} onClose={onClose}>
      <FormError message={save.error ? errorMessage(save.error) : undefined} />
      <p>
        {t("Only you see it this way. An emergency and visitors at the gate always stay on top.")}
      </p>
      <ol className="divide-y divide-border">
        {rows.map((row, i) => (
          <li key={row.name} className="flex items-center gap-2 py-1">
            <label className="flex min-h-11 min-w-0 flex-1 items-center gap-3">
              <input
                type="checkbox"
                className="size-5 shrink-0"
                checked={row.shown}
                disabled={row.stays}
                onChange={(event) =>
                  setRows(
                    rows.map((other) =>
                      other === row ? { ...row, shown: event.target.checked } : other,
                    ),
                  )
                }
              />
              <span className="min-w-0 break-words">{row.title}</span>
            </label>
            <Button
              variant="quiet"
              disabled={i === 0}
              aria-label={t("Move up: {part}", { part: row.title })}
              onClick={() => move(i, i - 1)}
            >
              <ArrowUp aria-hidden />
            </Button>
            <Button
              variant="quiet"
              disabled={i === rows.length - 1}
              aria-label={t("Move down: {part}", { part: row.title })}
              onClick={() => move(i, i + 1)}
            >
              <ArrowDown aria-hidden />
            </Button>
          </li>
        ))}
      </ol>
      <DialogActions onCancel={onClose}>
        <Button
          variant="quiet"
          onClick={() =>
            setRows(
              [...rows].sort((a, b) => a.usual - b.usual).map((row) => ({ ...row, shown: true })),
            )
          }
        >
          {t("Back to the usual order")}
        </Button>
        <Button variant="primary" busy={save.isPending} onClick={() => save.mutate(rows)}>
          {t("Save")}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
