"use client";

import { useEffect } from "react";

/**
 * Keeps what someone is typing on the device, so that it survives a lost connection, a reload and a phone
 * that closes the page. Nothing is sent from here: the person does that once there is a connection.
 */
const prefix = "communityos-draft:";

export const draftKey = (userId: string, ticketId: string, field: string) =>
  `${prefix}${userId}:${ticketId}:${field}`;

// Storage can be full or switched off. Then there simply is no draft.
export function readDraft(key: string): string {
  try {
    return localStorage.getItem(key) ?? "";
  } catch {
    return "";
  }
}

export function saveDraft(key: string, text: string) {
  try {
    if (text) localStorage.setItem(key, text);
    else localStorage.removeItem(key);
  } catch {}
}

/** Called on sign-out: the next person at this device must not find them. */
export function forgetDrafts() {
  try {
    for (const key of Object.keys(localStorage)) {
      if (key.startsWith(prefix)) localStorage.removeItem(key);
    }
  } catch {}
}

/** Saves the text with every change, so that not even the last word is lost. */
export function useDraft(key: string, text: string, ready = true) {
  useEffect(() => {
    if (ready) saveDraft(key, text);
  }, [key, text, ready]);
}
