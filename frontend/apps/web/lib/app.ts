/**
 * The app from a store shows these same screens. This is what they may ask it for. The other half is
 * frontend/apps/mobile/src/bridge.ts, and both have to agree. See ADR-0059.
 *
 * Apps are updated later than screens, so ask only what `appCan` says that this one knows.
 */
export type Permission = "granted" | "denied" | "undetermined";

type Asks = {
  "messages.permission": { with?: undefined; gives: Permission };
  "messages.token": { with?: undefined; gives: string | null };
  "messages.reminder": { with: { at?: string; title?: string; text?: string }; gives: null };
  settings: { with?: undefined; gives: null };
  share: { with: { text: string }; gives: null };
  print: { with?: undefined; gives: null };
  calendar: {
    with: { title: string; place: string; starts: string; ends: string; allDay: boolean };
    gives: null;
  };
};
type Ask = keyof Asks;

type About = { kind: "resident" | "guard"; service: "fcm" | "apns"; can: string[] };

declare global {
  interface Window {
    communityOSApp?: About;
    ReactNativeWebView?: { postMessage(text: string): void };
  }
}

/** Undefined in a browser. */
export const app = () => (typeof window === "undefined" ? undefined : window.communityOSApp);

export const appCan = (ask: Ask) => !!app()?.can.includes(ask) && !!window.ReactNativeWebView;

let last = 0;

export function askApp<A extends Ask>(ask: A, values?: Asks[A]["with"]): Promise<Asks[A]["gives"]> {
  const id = ++last;
  return new Promise((done, failed) => {
    const hear = (event: Event) => {
      const { detail } = event as CustomEvent<{ id: number; ok: boolean; value: Asks[A]["gives"] }>;
      if (detail.id !== id) return;
      window.removeEventListener("communityos-app", hear);
      if (detail.ok) done(detail.value);
      else failed(new Error(`The app could not do ${ask}.`));
    };
    window.addEventListener("communityos-app", hear);
    window.ReactNativeWebView!.postMessage(JSON.stringify({ id, ask, with: values }));
  });
}

/** An app that cannot print would do nothing when asked, so it gets no button. */
export const canPrint = () => !app() || appCan("print");

export const print = () => {
  if (app()) void askApp("print").catch(() => {});
  else window.print();
};
