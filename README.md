# CommunityOS

Runs housing societies: people, units, owners, committees, notices, gates, visitors, maintenance, accounts, purchasing, staff,
clubs, documents and reports, and an app for residents. One installation serves many management companies and societies, kept strictly apart.
A customer who wants one of their own gets the same software on their own server.

**Status:** all 12 phases of the plan are built, and Phases 13 to 21, without 16 (online payment), of the [additions](docs/product/mygate-gap-analysis.md). It is **not open for real customers yet**: [what is still missing](docs/operations/release-readiness.md). What it does: sign-in, customer accounts, roles and audit trail; buildings and units,
owners and occupants with their history, committees, meetings, resolutions, notices, and management companies; for
residents an installable app with messages, neighbours, vehicles and requests to the office; at the gates shifts,
visitor passes with QR codes, household help, parcels, incidents, alarms, patrols, passes for things that leave, parking and work without a connection; for maintenance requests
with photos and deadlines, teams, equipment, regular work, contracts and spare parts; for the accounts double-entry books, monthly
bills, payments, expenses, corrections, comparison with the bank and reports; clubs with memberships, member
cards, bookings, waiting lists, events, classes, a restaurant and books of their own; for purchases vendors with their own login,
prices, orders, contracts, bills, budgets and approvals by amount; for staff a roster, attendance, leave and monthly pay records;
shared documents with a virus check, messages on devices and phones, and reports with files; a connection for QR and card readers,
barriers and attendance machines, tried with simulators because no make is chosen yet; and plans with prices, trials, invoices to customers, resellers,
separate installations, and support staff who look into a society only when its administrator agrees.

- Plan: [master blueprint](docs/master-development-blueprint.md), and
  [what the review changed in it](docs/architecture/blueprint-review.md)
- Design: [containers](docs/architecture/container-diagram.md),
  [domains](docs/architecture/domain-boundaries.md), [threats](docs/architecture/threat-model.md),
  [roles](docs/architecture/rbac-matrix.md), [decisions](docs/decisions)
- What it can do: [FEATURES.md](FEATURES.md)
- API: [API.md](API.md), made from [backend/api/openapi.yaml](backend/api/openapi.yaml)
- Using it: [guides for each kind of person](docs/manuals/README.md)
- Trying it with a few people: [the trial](docs/runbooks/trial.md)
- Running it: [deployment](docs/operations/deployment.md), [monitoring](docs/operations/monitoring.md), [load test](docs/operations/load-test.md), [runbooks](docs/runbooks)
- Keeping it safe: [security](docs/security/README.md), [personal data](docs/security/privacy.md)
- What it is for: [requirements](docs/product/requirements.md), and [what is missing compared with MyGate](docs/product/mygate-gap-analysis.md)

## Start

Needs Docker, Go 1.27, Node.js 24 and pnpm 10.

```sh
make setup            # creates .env, installs tools and dependencies
make services migrate-up seed
make dev              # http://localhost:3000, emails at http://localhost:8025
```

Every seeded person has the password `communityos-dev`:

| Sign in as | To see |
| --- | --- |
| `platform@example.com` | All customer accounts |
| `prices@example.com`, `billing@example.com`, `support@example.com` | Who sets plans and prices, who records payments of customers, and who asks to look inside |
| `coastal.admin@example.com`, `maple.admin@example.com` | A reseller, and its customer |
| `hilltop.admin@example.com` | A customer whose trial is over, with some days left to choose a plan |
| `manager@example.com` | A management company with two societies |
| `lakeview.admin@example.com`, `lakeview.office@example.com`, `palm.admin@example.com` | One society of that company each |
| `joint.admin@example.com` | Who connects devices and gives out gate cards, see [devices](docs/runbooks/devices.md) |
| `gates.admin@example.com` | Who prints the code with which visitors ask a home |
| `president@example.com`, `secretary@example.com` | Committee members of the first society, who need no two-step verification |
| `owner@example.com` | An owner who rents their flat out, with bills to pay |
| `resident@example.com` | A tenant in one society who owns a flat in another |
| `guard@example.com`, `guard.back@example.com`, `guard.north@example.com` | A guard at each gate. The north gate has a barrier and a reader to connect |
| `supervisor@example.com` | Who supervises the guards, and prepares devices for the gates |
| `palm.host@example.com`, `palm.guard@example.com`, `palm.desk@example.com`, `palm.supervisor@example.com`, `palm.office@example.com` | The second society, to try alarms, patrols, parking and the desk of a building |
| `host@example.com` | An owner who lives there, to answer for visitors |
| `maintenance@example.com` | Who runs maintenance: teams, equipment, plans, contracts, parts |
| `plumbing@example.com`, `electrical@example.com` | The supervisors of two maintenance teams |
| `technician@example.com` | Who does the work of the plumbing team |
| `joint.secretary@example.com` | Who shares documents, words messages and sees what did not arrive |
| `accountant@example.com` | Who prepares bills and records payments and expenses |
| `treasurer@example.com`, `palm.treasurer@example.com` | Who approves them, and a society whose books are not open yet |
| `club.manager@example.com`, `arts.manager@example.com` | Who runs the sports club, and who runs the arts circle of the same society |
| `club.desk@example.com`, `club.waiter@example.com` | The reception and the restaurant of the sports club |
| `club.accountant@example.com` | Who keeps the books of the sports club, and no others |
| `purchasing@example.com` | Who asks vendors for prices and makes orders |
| `joint.treasurer@example.com`, `vice.president@example.com` | Who approves orders: the first and the second step |
| `pumps@example.com`, `hardware@example.com`, `pest@example.com` | Three vendors, who see only what is theirs |
| `hr@example.com` | Who keeps the records of staff, the roster and the pay |
| `housekeeping@example.com` | The supervisor of a gardener and a cleaner |
| `gardener@example.com`, `driver@example.com` | Staff, who check in and ask for leave |
| `sunrise.admin@example.com` | A society of another customer |
| `willow.admin@example.com`, `willow.treasurer@example.com` | A society that has just begun, to bring in lists |
| `bright.admin@example.com` | A management company that Sunrise could hire |

The prices in the seed are invented. The owner enters the real ones under Plans and prices.

Before real money is recorded, an accountant has to confirm the points in
[ADR-0003](docs/decisions/ADR-0003-accounting-boundary.md). Pay records contain no legal deductions, see
[ADR-0024](docs/decisions/ADR-0024-staff.md). Nothing is deleted until a lawyer has confirmed the periods in
[ADR-0025](docs/decisions/ADR-0025-documents.md).

Administrators, treasurers, accountants, and the managers of clubs, purchasing and staff must set up two-step verification before their role works. Any authenticator app will do.

To run everything in containers instead: `docker compose --profile app up --build`, then
`docker compose --profile app run --rm migrate migrate seed`.

## Check

```sh
make test               # unit tests
make test-integration   # against PostgreSQL, Redis and file storage
make build test-e2e     # browser tests, on a database of their own
make test-dedicated     # sets up, upgrades and restores a separate installation in containers
make lint
make help               # everything else
```
