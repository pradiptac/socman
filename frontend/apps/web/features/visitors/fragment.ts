"use client";

import { useSyncExternalStore } from "react";

const follow = (changed: () => void) => {
  window.addEventListener("hashchange", changed);
  return () => window.removeEventListener("hashchange", changed);
};

/** What comes after the # of the address, which browsers send to nobody. Null until the page runs in one. */
export const useFragment = () =>
  useSyncExternalStore<string | null>(
    follow,
    () => window.location.hash.slice(1),
    () => null,
  );

export const isToken = (text: string) => /^[\w-]{20,100}$/.test(text);
