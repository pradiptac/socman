/**
 * What a gate device keeps: its own keys and, during a shift, the passes of the day and what was recorded
 * without a connection. Everything about people is encrypted with a key that lasts for one shift, and goes
 * with it. See docs/decisions/ADR-0015-offline-gate.md.
 */
import type { OfflineBundle, OfflineEvent } from "@/lib/api/client";
import { t, wordsFile } from "@/lib/language";

import { newStoreKey, seal, unseal, type Sealed } from "./seal";

export type ThisDevice = {
  id: string;
  name: string;
  gateId: string;
  gateName: string;
  pair: CryptoKeyPair;
  serverKey: CryptoKey;
};
type StoredShift = { id: string; key: CryptoKey; bundle: Sealed };
type StoredEvent = { id: string; at: number; content: Sealed };

export type OpenShift = { id: string; bundle: OfflineBundle; events: OfflineEvent[] };

let opened: Promise<IDBDatabase> | undefined;

function database(): Promise<IDBDatabase> {
  opened ??= new Promise<IDBDatabase>((resolve, reject) => {
    const request = indexedDB.open("communityos-gate", 1);
    request.onupgradeneeded = () => {
      request.result.createObjectStore("device");
      request.result.createObjectStore("shift");
      request.result.createObjectStore("events", { keyPath: "id" });
    };
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => {
      opened = undefined;
      reject(request.error);
    };
  });
  return opened;
}

async function run<T>(
  names: string[],
  mode: IDBTransactionMode,
  work: (store: (name: string) => IDBObjectStore) => IDBRequest<T> | void,
): Promise<T | undefined> {
  const db = await database();
  return new Promise((resolve, reject) => {
    const transaction = db.transaction(names, mode, { durability: "strict" });
    const request = work((name) => transaction.objectStore(name));
    transaction.oncomplete = () => resolve(request?.result);
    transaction.onabort = transaction.onerror = () => reject(transaction.error);
  });
}

const only = "this";

export const readDevice = () =>
  run<ThisDevice | undefined>(["device"], "readonly", (store) => store("device").get(only));

export const saveDevice = (device: ThisDevice) =>
  run(["device"], "readwrite", (store) => void store("device").put(device, only));

const readShift = () =>
  run<StoredShift | undefined>(["shift"], "readonly", (store) => store("shift").get(only));

/** Replaces what is stored of the same shift, and starts anew with a key of its own for another one. */
export async function saveBundle(bundle: OfflineBundle) {
  const before = await readShift();
  const same = before?.id === bundle.shift_id;
  const key = same ? before.key : await newStoreKey();
  const shift: StoredShift = { id: bundle.shift_id, key, bundle: await seal(key, bundle) };
  await run(["shift", "events"], "readwrite", (store) => {
    if (!same) store("events").clear();
    store("shift").put(shift, only);
  });
}

export async function openShift(): Promise<OpenShift | undefined> {
  const shift = await readShift();
  if (!shift) return undefined;
  const stored = await run<StoredEvent[]>(["events"], "readonly", (store) =>
    store("events").getAll(),
  );
  const events = await Promise.all(
    (stored ?? [])
      .sort((a, b) => a.at - b.at)
      .map((event) => unseal<OfflineEvent>(shift.key, event.content)),
  );
  return { id: shift.id, bundle: await unseal<OfflineBundle>(shift.key, shift.bundle), events };
}

export async function addEvent(event: OfflineEvent) {
  const shift = await readShift();
  if (!shift) throw new Error("Nothing is stored for a shift.");
  const row: StoredEvent = {
    id: event.id,
    at: Date.now(),
    content: await seal(shift.key, event),
  };
  await run(["events"], "readwrite", (store) => void store("events").add(row));
}

export const removeEvents = (ids: string[]) =>
  run(["events"], "readwrite", (store) => ids.forEach((id) => store("events").delete(id)));

/** Removes everything about people, and with the key the means to read any copy. */
export const forgetShift = () =>
  run(["shift", "events"], "readwrite", (store) => {
    store("shift").clear();
    store("events").clear();
  });

export async function forgetDevice() {
  await forgetShift();
  await run(["device"], "readwrite", (store) => void store("device").clear());
  await caches.delete(pageCache);
}

/** The service worker reads this cache. See public/sw.js. */
const pageCache = "gate-1";
const page = "/gate/offline";

/** Keeps the page for work without a connection, with the files that it needs. It holds nobody's data. */
export async function keepPage() {
  const answer = await fetch(page, { cache: "no-store" });
  if (!answer.ok) throw new Error("The page is not available.");
  const words = wordsFile();
  const files = [
    ...filesOf(await answer.clone().text()),
    ...(words ? [new URL(words, location.origin).pathname] : []),
  ];
  const contents = await Promise.all(
    files.map(async (file) => {
      const content = await fetch(file);
      if (!content.ok) throw new Error(t("{file} is not available.", { file }));
      return [file, content] as const;
    }),
  );
  // Fonts are named in the styles, not in the page.
  for (const [file, content] of contents.filter(([name]) => name.endsWith(".css"))) {
    const text = await content.clone().text();
    for (const [, name] of text.matchAll(/url\("?([^)"]+\.woff2)"?\)/g)) {
      const font = new URL(name!, new URL(file, location.origin)).pathname;
      contents.push([font, await fetch(font)]);
    }
  }
  const cache = await caches.open(pageCache);
  const wanted = new Set([page, ...contents.map(([name]) => name)]);
  await Promise.all(contents.map(([name, content]) => cache.put(name, content)));
  await cache.put(page, answer);
  for (const request of await cache.keys()) {
    if (!wanted.has(new URL(request.url).pathname)) await cache.delete(request);
  }
}

/** The scripts and styles that a page of this application names, whichever way it writes them. */
export const filesOf = (html: string) => [
  ...new Set(
    [...html.matchAll(/static\/[\w./~%()[\]-]+?\.(?:js|css)/g)].map((m) => `/_next/${m[0]}`),
  ),
];
