"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";

/**
 * Which dialog of a screen is open, and what the last one achieved.
 *
 * An opened dialog holds the record as it was at that moment. A copy that arrives while someone types must
 * not lend its version number to their older text.
 */
export function useDialogs<T extends { name: string }>(first?: T) {
  const client = useQueryClient();
  const [open, setOpen] = useState<T | undefined>(first);
  const [done, setDone] = useState<string>();
  const close = () => setOpen(undefined);
  return {
    open,
    done,
    show(dialog: T) {
      setDone(undefined);
      setOpen(dialog);
    },
    close,
    /** Closes the dialog or goes on to the next, says what happened and reads the whole screen again. */
    finish(message: string, next?: T) {
      setOpen(next);
      setDone(message);
      return client.invalidateQueries();
    },
  };
}

/** Whether a link asked to begin with something, like `?new=1`. It asks once: coming back does not repeat it. */
export function useAsked(name: string): boolean {
  const [asked] = useState(useSearchParams().has(name));
  useEffect(() => {
    if (asked) window.history.replaceState(null, "", window.location.pathname);
  }, [asked]);
  return asked;
}
