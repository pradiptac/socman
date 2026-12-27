# ADR-0007: Web client

**Status:** accepted for Phase 1

- **The browser talks to the API directly**, on the same origin, with cookies it cannot read. Next.js renders the
  frame of each page but never holds a session or fetches business data, so authorization stays in one place.
- **Types are generated from OpenAPI.** A changed endpoint breaks the build of the web client, not its users.
- **The active workspace belongs to the session**, so all tabs share it. When one tab changes it, the others
  reload. Otherwise a tab still showing one society would act on another.
- **Every page is rendered on request**, because the content security policy needs a new nonce each time. The
  pages are small and private, so there is little to cache.
- **Nothing personal is stored for offline use.** The app can be installed. Its service worker (`public/sw.js`) keeps
  one page, which says that there is no connection. It stores no screens and never touches answers of the API, because
  a phone may be shared or lost. The one exception is a registered device at a gate, with rules of its own (ADR-0015).
- **Name plates.** The workspace is shown as an enamel name plate, blue for a society, green for a management
  company and purple for platform staff (colours changed in ADR-0063). Staff of several societies must never wonder where they are.
