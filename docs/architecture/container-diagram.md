# Containers

```mermaid
flowchart TB
  b[Browser] --> e[Edge proxy]
  d[Readers, barriers, attendance machines] -- /api/v1/device-gateway --> e
  e --> w[Next.js web]
  e -- /api/v1 --> a[Go API]
  a --> pg[(PostgreSQL)]
  a --> s[(File storage)]
  b -- signed link --> s
  k[Go worker] --> pg
  k --> r[(Redis)]
  k --> smtp[SMTP]
  k --> s
  k --> v[ClamAV]
  k --> push[Push services of the browsers]
  m[migrate CLI] --> pg
```

| Container | Responsibility | State |
|---|---|---|
| `edge` | TLS, one origin for web and API, and the client address that throttling and audit rely on | Certificates |
| `web` | UI, PWA shell. In development it also forwards `/api/v1` | None |
| `api` | All business operations, authentication, authorization | None |
| `worker` | Relays the outbox to Redis, runs jobs | None |
| `migrate` | Schema migrations, bootstrap admin, development seed, and what a separate installation includes | None |
| PostgreSQL | Source of truth, including every business event | Durable |
| File storage | Uploaded documents, in a private bucket that speaks the S3 protocol | Durable |
| ClamAV | Looks for viruses in uploads. While it is down, new files stay closed | Disposable |
| Redis | Job transport only. Losing it loses no business event | Disposable |

The API does not need Redis: login throttling is held in PostgreSQL, so a Redis outage delays email but
does not stop sign-in or weaken brute-force protection.

`api`, `worker` and `migrate` are three commands in one Go module and one image. Metrics and health
endpoints listen on a separate operations port that must not be exposed publicly.

A customer with an installation of their own has all of these once more, on their own server, from the same images
([ADR-0032](../decisions/ADR-0032-separate-installations.md)).
