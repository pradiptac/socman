# Containers

```mermaid
flowchart TB
  b[Browser] --> w[Next.js web]
  w -- /api/v1 rewrite --> a[Go API]
  a --> pg[(PostgreSQL)]
  k[Go worker] --> pg
  k --> r[(Redis)]
  k --> smtp[SMTP]
  m[migrate CLI] --> pg
```

| Container | Responsibility | State |
|---|---|---|
| `web` | UI, PWA shell. Proxies `/api/v1` so cookies stay same-origin | None |
| `api` | All business operations, authentication, authorization | None |
| `worker` | Relays the outbox to Redis, runs jobs | None |
| `migrate` | Schema migrations, bootstrap admin, development seed | None |
| PostgreSQL | Source of truth, including every business event | Durable |
| Redis | Job transport only. Losing it loses no business event | Disposable |

The API does not need Redis: login throttling is held in PostgreSQL, so a Redis outage delays email but
does not stop sign-in or weaken brute-force protection.

`api`, `worker` and `migrate` are three commands in one Go module and one image. Metrics and health
endpoints listen on a separate operations port that must not be exposed publicly.
