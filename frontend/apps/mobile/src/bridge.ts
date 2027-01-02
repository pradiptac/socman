/*
 * What the web screens may ask the app. The other half is frontend/apps/web/lib/app.ts, and both have to agree. A
 * screen that is older or newer than the app must go on working, so `can` says what this app knows.
 */
export type Permission = "granted" | "denied" | "undetermined";

export type Asks = {
  /** Whether the person allows messages. */
  "messages.permission": { with: object; gives: Permission };
  /** Asks the person if need be, and gives the token of this phone, or null if they do not allow it. */
  "messages.token": { with: object; gives: string | null };
  /** Shows a message at a time, on the phone alone. Without a text it takes back the one before. */
  "messages.reminder": { with: { at?: string; title?: string; text?: string }; gives: null };
  settings: { with: object; gives: null };
  share: { with: { text: string }; gives: null };
  print: { with: object; gives: null };
  /** Opens the calendar of the phone with one entry filled in. The person saves it there. */
  calendar: {
    with: { title: string; place: string; starts: string; ends: string; allDay: boolean };
    gives: null;
  };
};
export type Ask = keyof Asks;

const asks: Record<Ask, true> = {
  "messages.permission": true,
  "messages.token": true,
  "messages.reminder": true,
  settings: true,
  share: true,
  print: true,
  calendar: true,
};

export type Asked = { id: number; ask: Ask; with: Record<string, unknown> };

/** Null for anything that is not one of the questions above. */
export function read(text: string): Asked | null {
  let said: unknown;
  try {
    said = JSON.parse(text);
  } catch {
    return null;
  }
  if (typeof said !== "object" || said === null) return null;
  const { id, ask, with: values } = said as Partial<Asked>;
  if (typeof id !== "number" || typeof ask !== "string" || !Object.hasOwn(asks, ask)) return null;
  return { id, ask, with: typeof values === "object" && values !== null ? values : {} };
}

/** Text inside a script. JSON alone may hold what ends a line of a script or the script itself. */
const literal = (value: unknown) =>
  JSON.stringify(value)
    .replace(/</g, "\\u003c")
    .replace(/\u2028/g, "\\u2028")
    .replace(/\u2029/g, "\\u2029");

export type About = {
  kind: "resident" | "guard";
  /** Who brings the messages: Google or Apple. */
  service: "fcm" | "apns";
  can: Ask[];
};

export const introduce = (about: About) =>
  `window.communityOSApp = Object.freeze(${literal(about)}); true;`;

export const answer = (id: number, ok: boolean, value: unknown = null) =>
  `window.dispatchEvent(new CustomEvent("communityos-app", { detail: ${literal({ id, ok, value })} })); true;`;

/** Goes there as if a link had been pressed. */
export const goTo = (address: string) => `window.location.assign(${literal(address)}); true;`;
