# Deployment

```
browser ── https ── edge (Caddy) ─┬─ /api/v1/* ── api ──── PostgreSQL
                                  └─ the rest ─── web       │
                                        worker ─────────────┴── Redis, SMTP, ClamAV, push services
   └── https, signed links ── file storage ── api
```

`docker-compose.yml` runs this topology locally (`--profile app`). It is not a production configuration: its
passwords are public, and it has no backups. No hosting provider has been chosen yet for the shared installation.

**The system of one customer** has scripts for all of it, on one server: `infrastructure/dedicated`, and the
[runbook](../runbooks/dedicated-installation.md). They follow the rules below, and are the example for any other installation.

`make images RELEASE=0.11.0` builds the images of a release. The name is written into the program, so that `migrate manifest` can tell what runs. Every
installation starts these same images.

## Rules that security depends on

- **Only the edge is reachable from outside.** It must replace `X-Forwarded-For` with the address it sees
  itself. `infrastructure/docker/Caddyfile` does. Sign-in limits and the audit trail rely on it, and
  `make smoke` checks it.
- **Leave `API_URL` unset on the web container.** It is for development. Next.js passes on a client's own
  `X-Forwarded-For`.
- `TRUSTED_PROXIES` names the networks of the edge, and no wider.
- Port 9090 of the api and worker (`/livez`, `/readyz`, `/metrics`) stays private.
- **The virus scanner (`CLAMAV_ADDR`) listens on the private network only.** It has no password. It needs about 1.5 GB of memory and must reach its
  update server each day. While it is down, new files stay closed and are checked later.
- **The simulators for SMS, WhatsApp and push are refused in production.** Leave `SMS_PROVIDER` and `WHATSAPP_PROVIDER` empty until a company is chosen.
- The worker calls the push services of the browsers over https. If outgoing traffic is limited, allow the hosts listed in
  `backend/internal/platform/push/push.go`.
- **Devices reach us through the edge like browsers do**, at `/api/v1/device-gateway`, over https. Requests there may stay open for 15 seconds, so an
  idle limit in front of the edge must be longer. They show as slow requests in the metrics; leave them out of an alert on duration.
- **The bucket is private.** Turn on encryption at rest and block all public access. The API's key may read and write
  objects in this bucket and nothing else. Browsers download through signed links from `S3_PUBLIC_ENDPOINT`.
- **Give `S3_PUBLIC_ENDPOINT` to the web container as well.** Photos load straight from the storage, and the content security
  policy allows images from this address only. Without it, photos do not show.
- **Serve `/sw.js` and `/offline.html` as they are**, without a long cache lifetime, so that a new service worker reaches
  every phone.
- **Allow the camera for the site itself** (`Permissions-Policy: camera=(self)`, which the web container sends). Browsers
  offer the camera, and the keys of gate devices, only over https.
- `APP_ENV=production` requires https (for the storage address too), marks cookies `Secure`, requires TLS for SMTP, and refuses `seed` and
  `migrate down`.

## Database logins

An administrator creates these once, with managed passwords:

```sql
CREATE ROLE communityos_app NOLOGIN;                                      -- holds the privileges
CREATE ROLE communityos_api LOGIN PASSWORD '…' IN ROLE communityos_app;   -- DATABASE_URL
CREATE ROLE communityos_owner LOGIN PASSWORD '…';                         -- MIGRATION_DATABASE_URL
CREATE DATABASE communityos OWNER communityos_owner;
```

The api and worker must never use the owner: row security does not apply to it.

## First release

1. Set every variable of `.env.example` from a secret manager. Back up `ENCRYPTION_KEY` separately: without it
   every authenticator enrolment, the six-digit gate codes, the phone numbers of visitors and for urgent messages, and the devices that show messages are lost, every guard's
   device has to be prepared again, every reader, barrier and attendance machine connected again, and every gate card given out again.
2. `migrate up`, then start api, worker, web and edge.
3. `migrate platform-user -email you@example.com -name "Your Name"` emails the first administrator an
   invitation. Platform staff can be created only this way.

## Every release

1. `migrate up` from the new image, before the new containers start. Migrations must therefore work with the
   version still running: add first, remove one release later.
2. Replace api, worker and web. All three stop cleanly on `SIGTERM`.
3. Check `/readyz` and sign in once.

To go back, deploy the previous images. The schema stays.

## Watch

| Signal | Meaning |
| --- | --- |
| `/readyz` fails | PostgreSQL, or for the worker Redis, is unreachable |
| The outbox backlog metrics of the worker grow | Emails are late, or new files stay closed because the scanner is down: see [outbox](../runbooks/outbox.md) |
| A device is silent | The app tells the supervisor. If many are silent at once, look at the edge and the worker: see [devices](../runbooks/devices.md) |
| Rising `5xx` in the api request metrics | Search the log for the `request_id` shown to the user |

## Not there yet

Backups with restore drills for the shared installation, alerting and tracing (Phase 12); deleting what is past its period (ADR-0025).
Until then, back up the bucket together with the database, or use the scripts of `infrastructure/dedicated`.
