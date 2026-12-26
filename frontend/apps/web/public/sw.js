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

/*
 * Messages for this device. They say no more than an email does, and lead to a screen that asks for the
 * sign-in. The path comes from our own server, and anything that leads elsewhere is ignored.
 */
self.addEventListener("push", (event) => {
  let message = {};
  try {
    message = event.data.json();
  } catch {
    // Browsers demand that something shows for every message.
  }
  const { tag, title = "CommunityOS", text = "", path = "/messages" } = message;
  event.waitUntil(
    self.registration.showNotification(title, {
      body: text,
      tag, // A message that comes twice shows once.
      icon: "/icons/icon-192.png",
      data: { path },
    }),
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const wanted = new URL(event.notification.data?.path ?? "/messages", self.location.origin);
  const address = wanted.origin === self.location.origin ? wanted.href : self.location.origin;
  event.waitUntil(
    self.clients.matchAll({ type: "window" }).then(async (windows) => {
      // Someone may be writing in the window that is open, so it stays as it is.
      const same = windows.find((w) => w.url === address);
      return same ? same.focus() : self.clients.openWindow(address);
    }),
  );
});

self.addEventListener("fetch", (event) => {
  const { pathname, origin } = new URL(event.request.url);
  if (event.request.mode === "navigate") {
    event.respondWith(fetch(event.request).catch(() => withoutConnection(pathname)));
  } else if (origin === self.location.origin && pathname.startsWith("/_next/static/")) {
    // Their names change with their content, so a kept one is never out of date.
    event.respondWith(fromGate(pathname).then((kept) => kept ?? fetch(event.request)));
  }
});
