/*
 * Makes the app installable and says so when there is no connection.
 *
 * It keeps one page, which holds nothing about anybody. Screens, answers of the API and files are never
 * stored: they hold personal data, and a phone may be shared or lost. See ADR-0007.
 */
const cacheName = "offline-1"; // Change it together with offline.html.
const page = "/offline.html";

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
        Promise.all(names.filter((n) => n !== cacheName).map((n) => caches.delete(n))),
      )
      .then(() => self.clients.claim()),
  );
});

self.addEventListener("fetch", (event) => {
  if (event.request.mode !== "navigate") return;
  event.respondWith(fetch(event.request).catch(() => caches.match(page)));
});
