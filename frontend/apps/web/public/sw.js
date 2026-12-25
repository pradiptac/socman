/*
 * Makes the app installable and says so when there is no connection.
 *
 * It keeps one page, which holds nothing about anybody. Screens, answers of the API and files are never
 * stored: they hold personal data, and a phone may be shared or lost. See ADR-0007.
 *
 * On a registered gate device the app itself also keeps the page for work without a connection, with its
 * scripts, in the second cache. That page is as empty as the first: see ADR-0015 for what it reads.
 */
const cacheName = "offline-1"; // Change it together with offline.html.
const page = "/offline.html";
const gateCache = "gate-1"; // The name is also in features/gate/offline/store.ts.
const gatePage = "/gate/offline";

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches
      .open(cacheName)
      .then((cache) => cache.add(new Request(page, { cache: "reload" })))
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((names) =>
        Promise.all(
          names.filter((n) => n !== cacheName && n !== gateCache).map((n) => caches.delete(n)),
        ),
      )
      .then(() => self.clients.claim()),
  );
});

const fromGate = (path) => caches.match(path, { cacheName: gateCache, ignoreSearch: true });

async function withoutConnection(path) {
  const kept = await fromGate(gatePage);
  if (!kept) return caches.match(page);
  return path === gatePage ? kept : Response.redirect(gatePage);
}

self.addEventListener("fetch", (event) => {
  const { pathname, origin } = new URL(event.request.url);
  if (event.request.mode === "navigate") {
    event.respondWith(fetch(event.request).catch(() => withoutConnection(pathname)));
  } else if (origin === self.location.origin && pathname.startsWith("/_next/static/")) {
    // Their names change with their content, so a kept one is never out of date.
    event.respondWith(fromGate(pathname).then((kept) => kept ?? fetch(event.request)));
  }
});
