"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

/**
 * Which dialog of a screen is open, and what the last one achieved.
 *
 * An opened dialog holds the record as it was at that moment. A copy that arrives while someone types must
 * not lend its version number to their older text.
 */
export function useDialogs<T extends { name: string }>() {
  const client = useQueryClient();
  const [open, setOpen] = useState<T>();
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
