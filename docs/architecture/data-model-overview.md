# Data model

## Tenancy

`tenant` is the commercial and isolation boundary. `organization` is a management company or reseller
inside a tenant. `society` is one community. A society always belongs to exactly one tenant.

A tenant is not a society: a management company is one tenant with many societies, while a directly
onboarded society is one tenant with one society.

## Phase 1 tables

```mermaid
erDiagram
  TENANTS ||--o{ ORGANIZATIONS : has
  TENANTS ||--o{ SOCIETIES : owns
  ORGANIZATIONS |o--o{ SOCIETIES : manages
  USERS ||--o{ MEMBERSHIPS : holds
  TENANTS ||--o{ MEMBERSHIPS : admits
  SOCIETIES |o--o{ MEMBERSHIPS : admits
  USERS ||--o{ ROLE_ASSIGNMENTS : receives
  ROLES ||--o{ ROLE_ASSIGNMENTS : grants
  ROLES ||--o{ ROLE_PERMISSIONS : contains
  PERMISSIONS ||--o{ ROLE_PERMISSIONS : listed_in
  USERS ||--o{ CREDENTIALS : proves
  USERS ||--o{ SESSIONS : opens
  SESSIONS ||--o{ REFRESH_TOKENS : rotates
  USERS ||--o| MFA_FACTORS : enrols
  USERS ||--o{ RECOVERY_CODES : keeps
```

A **membership** says a user belongs to a tenant or society. A **role assignment** says what they may
do there. Both are needed: when a membership ends, its role assignments stop working at once, even if
nobody revokes them.

## Phase 2 tables

```mermaid
erDiagram
  SOCIETIES ||--o{ BUILDINGS : has
  BUILDINGS ||--o{ FLOORS : has
  BUILDINGS ||--o{ UNITS : contains
  FLOORS |o--o{ UNITS : "are on"
  SOCIETIES ||--o{ RESIDENTS : registers
  USERS |o--o{ RESIDENTS : "signs in as"
  UNITS ||--o{ OWNERSHIPS : "owned in"
  RESIDENTS ||--o{ OWNERSHIPS : holds
  FILES |o--o{ OWNERSHIPS : proves
  UNITS ||--o{ OCCUPANCIES : "used in"
  OCCUPANCIES ||--o{ HOUSEHOLD_MEMBERS : "lived in by"
  RESIDENTS ||--o{ HOUSEHOLD_MEMBERS : "is one of"
  COMMITTEES ||--o{ COMMITTEE_MEMBERS : "served by"
  RESIDENTS ||--o{ COMMITTEE_MEMBERS : serves
  COMMITTEES |o--o{ MEETINGS : holds
  MEETINGS ||--o{ AGENDA_ITEMS : plans
  MEETINGS ||--o{ MEETING_MINUTES : records
  MEETINGS |o--o{ RESOLUTIONS : "decided at"
  SOCIETIES ||--o{ APPROVAL_REQUESTS : "waits on"
  SOCIETIES ||--o{ NOTICES : publishes
  NOTICES ||--o{ NOTICE_READS : "read in"
  SOCIETIES ||--o{ MANAGEMENT_LINKS : offers
  MANAGEMENT_LINKS |o--o{ MEMBERSHIPS : "sends people as"
```

Ownerships, occupancies, household members and committee terms are periods from `valid_from` up to, but not
including, `valid_until` (ADR-0008). The view `property.current_access` reads who may see a unit today from them.

## Phase 3 tables

```mermaid
erDiagram
  RESIDENTS ||--o{ EMERGENCY_CONTACTS : names
  RESIDENTS ||--o{ CONSENTS : gives
  RESIDENTS ||--o{ IDENTITY_CHECKS : "was seen in"
  RESIDENTS ||--o{ VEHICLES : has
  UNITS ||--o{ VEHICLES : "are kept at"
  UNITS ||--o{ MOVE_REQUESTS : "asked about"
  MOVE_REQUESTS ||--o{ MOVE_REQUEST_PEOPLE : names
  MOVE_REQUESTS ||--o{ APPROVAL_REQUESTS : "decided in"
  USERS ||--o{ NOTIFICATIONS : "is told"
  NOTIFICATIONS ||--o{ DELIVERIES : "sent as"
  USERS ||--o{ MESSAGE_PREFERENCES : chooses
```

The view `property.current_links` says who is linked to which unit today, with or without a login, and
`resident.current_vehicles` which vehicles still count.

## Phase 4 tables

```mermaid
erDiagram
  SOCIETIES ||--o{ GATES : has
  GATES ||--o{ SHIFTS : "guarded in"
  GATES ||--o{ DEVICES : keeps
  DEVICES ||--o{ OFFLINE_BUNDLES : "is given"
  SHIFTS ||--o{ OFFLINE_BUNDLES : "works with"
  UNITS ||--o{ PASSES : invites
  PASSES ||--o{ CREDENTIALS : "shown as"
  HELPERS ||--o{ CREDENTIALS : "shown as"
  HELPERS ||--o{ HELPER_ENGAGEMENTS : works
  UNITS ||--o{ HELPER_ENGAGEMENTS : employs
  PASSES |o--o{ VISITS : "used for"
  HELPERS |o--o{ VISITS : comes
  UNITS |o--o{ VISITS : receives
  VISITS |o--o{ GATE_EVENTS : "happened as"
  GATE_EVENTS ||--o| EVENT_REVIEWS : "looked at in"
  GATES ||--o{ PARCELS : keeps
  UNITS ||--o{ PARCELS : gets
  SOCIETIES ||--o{ BLOCKLIST : refuses
  INCIDENTS ||--o{ INCIDENT_UPDATES : "followed up in"
```

The view `property.unit_hosts` says who answers for a unit today: its household or, while it stands empty, its owners.
Its `since` tells one household from the next. Passes, visits, parcels and engagements keep it as `household_since`, so
whoever moves in later does not see them.

## Phase 5 tables

```mermaid
erDiagram
  SOCIETIES ||--o{ DEPARTMENTS : has
  SOCIETIES ||--o| SETTINGS : "works by"
  SETTINGS ||--o{ HOLIDAYS : "is closed on"
  SETTINGS ||--o{ SLA_POLICIES : promises
  DEPARTMENTS |o--o{ CATEGORIES : "looks after"
  CATEGORIES ||--o{ TICKETS : "is about"
  CATEGORIES ||--o{ ASSETS : "belongs to"
  UNITS |o--o{ TICKETS : "asked for"
  ASSETS |o--o{ TICKETS : "worked on in"
  TICKETS ||--o{ TICKET_UPDATES : "happened as"
  TICKETS ||--o{ TICKET_PHOTOS : shows
  TICKETS ||--o{ TICKET_TASKS : "checked by"
  TICKETS ||--o{ WORK_LOGS : took
  TICKETS ||--o{ SLA_EVENTS : missed
  ASSETS ||--o{ ASSET_READINGS : "read as"
  ASSETS ||--o{ ASSET_DOCUMENTS : has
  ASSETS }o--o{ CONTRACTS : "covered by"
  ASSETS |o--o{ PLANS : "cared for by"
  PLANS ||--o{ PLAN_RUNS : "came round as"
  PLAN_RUNS ||--o| TICKETS : creates
  SPARE_PARTS ||--o{ STOCK_MOVEMENTS : "counted by"
  TICKETS |o--o{ STOCK_MOVEMENTS : uses
```

Updates, readings, movements, time and missed deadlines are only ever added. The view `maintenance.ticket_owners` says
whose request it is: the household that lived there when it was made, or whoever asked about a shared place.

## Phase 6 tables

```mermaid
erDiagram
  SOCIETIES ||--o{ LEGAL_ENTITIES : "acts as"
  LEGAL_ENTITIES ||--o{ BOOKS : keeps
  BOOKS ||--o{ FISCAL_YEARS : has
  FISCAL_YEARS ||--o{ PERIODS : "is split in"
  BOOKS ||--o{ ACCOUNTS : lists
  ACCOUNTS ||--o| MONEY_ACCOUNTS : "is a bank or cash in"
  BOOKS ||--o{ JOURNALS : records
  PERIODS |o--o{ JOURNALS : "posted in"
  JOURNALS ||--o{ JOURNAL_LINES : has
  ACCOUNTS ||--o{ JOURNAL_LINES : "moved by"
  JOURNALS |o--o| JOURNALS : reverses
  BOOKS ||--o{ CHARGES : asks
  CHARGES ||--o{ CHARGE_UNITS : "sets for"
  CHARGES }o--o{ TAXES : adds
  BOOKS ||--o{ BILLING_RUNS : prepares
  BILLING_RUNS ||--o{ INVOICES : holds
  UNITS ||--o{ INVOICES : owes
  INVOICES ||--o{ INVOICE_LINES : has
  UNITS ||--o{ PAYMENTS : pays
  PAYMENTS ||--o{ ALLOCATIONS : "used in"
  INVOICES ||--o{ ALLOCATIONS : "paid by"
  MONEY_ACCOUNTS ||--o{ EXPENSES : pays
  BOOKS ||--o{ CORRECTIONS : undoes
  MONEY_ACCOUNTS ||--o{ RECONCILIATIONS : "compared in"
  RECONCILIATIONS ||--o{ RECONCILED_LINES : finds
```

Every table names its book, and foreign keys keep a row from mixing two. The view `property.unit_owners` says who owns a
unit today, `finance.invoice_readers` and `finance.payment_readers` who may read a bill or payment as their own, and
`finance.ledger` is every posted line with its date.

## Phase 7 tables

```mermaid
erDiagram
  SOCIETIES ||--o{ CLUBS : has
  CLUBS |o--o{ BOOKS : keeps
  CLUBS ||--o{ PLANS : offers
  PLANS ||--o{ MEMBERSHIPS : "is taken as"
  MEMBERSHIPS ||--o{ PEOPLE : covers
  RESIDENTS |o--o{ PEOPLE : "is one of"
  MEMBERSHIPS ||--o{ TERMS : "runs for"
  MEMBERSHIPS ||--o{ MEMBERSHIP_EVENTS : "changed in"
  CLUBS ||--o{ FACILITIES : has
  FACILITIES ||--o{ RESOURCES : "is made of"
  FACILITIES ||--o{ HOURS : "is open in"
  FACILITIES ||--o{ CLOSURES : "is closed in"
  CLUBS ||--o{ EVENTS : holds
  RESOURCES |o--o{ SESSIONS : "is used in"
  EVENTS |o--o{ SESSIONS : "takes place in"
  SESSIONS ||--o{ BOOKINGS : "gives places to"
  MEMBERSHIPS ||--o{ BOOKINGS : makes
  BOOKINGS ||--o{ BOOKING_PEOPLE : "is for"
  BOOKINGS ||--o{ BOOKING_EVENTS : "changed in"
  FACILITIES ||--o{ MENU_ITEMS : serves
  FACILITIES ||--o{ ORDERS : takes
  ORDERS ||--o{ ORDER_ITEMS : lists
  BOOKS ||--o{ BILLS : counts
  MEMBERSHIPS |o--o{ BILLS : owes
  TERMS |o--o| BILLS : "is charged in"
  BOOKINGS |o--o| BILLS : "is charged in"
  ORDERS |o--o| BILLS : "is charged in"
  BILLS ||--o{ BILL_LINES : has
  BILLS ||--o{ BILL_ENTRIES : "is paid in"
  BILL_ENTRIES |o--o| BILL_ENTRIES : undoes
```

Every table names its club, and foreign keys keep a row from mixing two. A session is where places are taken: its checks and
its exclusion constraint make overbooking impossible (ADR-0021). The view `club.standings` says how a membership stands today.

## Phase 8 tables

```mermaid
erDiagram
  BOOKS ||--o{ VENDORS : "buys from"
  BOOKS ||--o| SETTINGS : "limits purchases with"
  BOOKS ||--o{ BUDGETS : "may spend"
  VENDORS ||--o{ VENDOR_CONTACTS : "is spoken for by"
  VENDORS ||--o{ VENDOR_DOCUMENTS : shows
  VENDORS ||--o{ VENDOR_BANK_DETAILS : "is paid to"
  VENDORS ||--o{ CONTRACTS : signs
  CONTRACTS |o--o{ CONTRACTS : renews
  BOOKS ||--o{ PURCHASE_REQUISITIONS : gets
  PURCHASE_REQUISITIONS ||--o{ REQUISITION_ITEMS : lists
  PURCHASE_REQUISITIONS ||--o{ QUOTATION_REQUESTS : "asks prices with"
  QUOTATION_REQUESTS ||--o{ QUOTATION_INVITATIONS : "is sent as"
  QUOTATION_INVITATIONS ||--o| QUOTATIONS : "is answered by"
  QUOTATIONS ||--o{ QUOTATION_ITEMS : prices
  PURCHASE_REQUISITIONS ||--o{ PURCHASE_ORDERS : becomes
  PURCHASE_ORDERS ||--o{ PURCHASE_ORDER_ITEMS : lists
  PURCHASE_ORDERS ||--o{ GOODS_RECEIPTS : "arrives in"
  GOODS_RECEIPTS ||--o{ GOODS_RECEIPT_ITEMS : counts
  PURCHASE_ORDERS |o--o{ VENDOR_INVOICES : "is charged in"
  CONTRACTS |o--o{ VENDOR_INVOICES : "is charged in"
  VENDOR_INVOICES ||--o{ VENDOR_PAYMENTS : "is paid in"
  EMPLOYEES |o--o{ EMPLOYEES : supervises
  EMPLOYEES ||--o{ PAY_RATES : earns
  EMPLOYEES ||--o{ EMPLOYEE_DOCUMENTS : has
  EMPLOYEES ||--o{ SHIFTS : works
  EMPLOYEES ||--o{ ATTENDANCE_EVENTS : "comes and goes in"
  ATTENDANCE_EVENTS ||--o| ATTENDANCE_CANCELLATIONS : "is taken out by"
  LEAVE_TYPES ||--o{ LEAVE_REQUESTS : "is taken as"
  EMPLOYEES ||--o{ LEAVE_REQUESTS : asks
  PAYROLL_RUNS ||--o{ PAYROLL_RECORDS : lists
  EMPLOYEES ||--o{ PAYROLL_RECORDS : "is paid in"
```

Everything about purchases names its book, so that a club and its society never mix. `procurement.current_contacts` and `hr.current_staff` say who
works for a vendor or here today, and access follows from them. `procurement.commitments` is what was ordered and not billed yet, and
`hr.attendance_days` the hours of each day.

## Conventions

- UUID keys, `timestamptz` in UTC, money as `bigint` minor units with a currency code.
- Every tenant-owned table has `tenant_id`. Every society-owned table also has `society_id`, tied to
  its tenant by a composite foreign key so a row cannot mix the two.
- Editable rows have an integer `version`. Updates that name a stale version fail with `409`.
- History is kept by dated rows, never by overwriting.
- Later domains are specified in blueprint §5.3 and corrected by `blueprint-review.md`.

## Phase 18 tables

```mermaid
erDiagram
  SOCIETIES ||--o{ GROUPS : has
  GROUPS ||--o{ GROUP_MEMBERS : "is joined by"
  GROUPS |o--o{ NOTICES : "is told in"
  GROUPS |o--o{ POLLS : "is asked in"
  POLLS ||--|{ QUESTIONS : asks
  QUESTIONS ||--o{ OPTIONS : "is answered with"
  POLLS ||--o{ PARTICIPATIONS : "was answered by"
  POLLS ||--o{ BALLOTS : collects
  PARTICIPATIONS |o--o| BALLOTS : "leads to, unless secret"
  BALLOTS ||--|{ ANSWERS : holds
```

- Groups are in the schema `organization`, polls in `poll`.
- A ballot has no time. In a secret poll it has a keyed hash while the poll is open. Afterwards shuffled copies without it take their place (ADR-0055).
- The views `organization.group_people` and `poll.voters` say who belongs and who may answer today.

## Phase 13 tables

```mermaid
erDiagram
  SOCIETIES ||--o| SETTINGS : "decides in"
  SOCIETIES ||--o{ EMERGENCY_NUMBERS : "asks to call"
  SOCIETIES ||--o{ EMERGENCIES : "is alarmed by"
  EMERGENCIES ||--|{ EMERGENCY_UPDATES : "goes on in"
  EMERGENCIES ||--o{ EMERGENCY_MESSAGES : "is told by SMS in"
  UNITS ||--o{ CHILD_ALERTS : "asks for"
  CHILD_ALERTS ||--o{ CHILD_EXITS : "happened as"
  SOCIETIES ||--o{ MATERIAL_PASSES : "lets things out by"
  PATROL_ROUTES ||--o{ PATROL_POINTS : "passes"
  PATROL_ROUTES ||--o{ PATROL_ROUNDS : "is walked in"
  PATROL_ROUNDS ||--o{ PATROL_SCANS : proves
  PATROL_ROUTES ||--o{ PATROL_MISSES : "was not walked at"
  UNITS |o--o{ PARKING_PLACES : "parks at"
  PARKING_PLACES |o--o{ VISITS : "is taken by"
```

- All are in the schema `security`, except `property.parking_places`.
- Updates of alarms, exits of children and scans are append-only.
- Codes of patrol points and parcels are kept as hashes.
- `security.gates.building_id` makes a gate the desk of a building. `security.visits` has a new kind, `society`, without a unit.

## Phase 12 tables

```mermaid
erDiagram
  USERS ||--o{ ACCOUNT_RECOVERIES : "is let back in by"
  TENANTS ||--o{ ACCOUNT_RECOVERIES : "gets an administrator by"
  AUDIT_EVENTS }o--|| AUDIT_COPIES : "are kept elsewhere in"
```

- `platform.account_recoveries` holds the request, how the person was checked, and who agreed. Never the number or a picture of an ID.
- `audit.copies` has one row for each day that was copied: its hash and until when the storage keeps it.
- `property.homes_of`, `property.household_since` and `iam.may_enter` are functions with the same answers as the views. They start from one person or unit, which keeps them fast with 50,000 units.

## Phase 11 tables

```mermaid
erDiagram
  MODULES ||--o{ PERMISSIONS : contains
  SUBSCRIPTION_PLANS ||--o{ PLAN_MODULES : includes
  MODULES ||--o{ PLAN_MODULES : "is in"
  SUBSCRIPTION_PLANS ||--o{ PLAN_PRICES : costs
  TENANTS ||--|| SUBSCRIPTIONS : has
  TENANTS ||--o{ SUBSCRIPTION_ENTITLEMENTS : "may use"
  TENANTS ||--o{ TENANTS : resells
  SOCIETIES ||--o{ USAGE_COUNTERS : "is counted in"
  SUBSCRIPTIONS ||--o{ SUBSCRIPTION_INVOICES : "is billed by"
  SUBSCRIPTION_INVOICES ||--|{ SUBSCRIPTION_INVOICE_LINES : "consists of"
  SUBSCRIPTION_PAYMENTS ||--o{ SUBSCRIPTION_ALLOCATIONS : pays
  SUBSCRIPTION_INVOICES ||--o{ SUBSCRIPTION_ALLOCATIONS : "is paid by"
  SOCIETIES ||--o{ SUPPORT_ACCESS : "is looked into by"
  TENANTS ||--o{ DEPLOYMENT_PROFILES : "runs on its own"
  DEPLOYMENT_PROFILES ||--o{ DEPLOYMENT_RELEASES : "was brought to"
```

- All are in the schema `platform`. Plans, prices, settings and installations have no tenant: only platform staff change them.
- `platform.installation` has one row, which says whether this database serves many customers or one. The application can only read it.
- Sent invoices, their lines, payments and allocations never change. A mistake is cancelled.
- `subscription_bills` and `subscription_credits` are views of what is open and what is left over. Neither is stored.
- `platform.current_support` is the view of visits that are open now. Sessions ask it at every request.

## Phase 10 tables

```mermaid
erDiagram
  SOCIETIES ||--o{ DEVICES : has
  GATES ||--o{ DEVICES : "is served by"
  DEVICES ||--o{ DEVICES : opens
  DEVICES ||--o{ DEVICE_EVENTS : notices
  DEVICES ||--o{ DEVICE_COMMANDS : "is told"
  DEVICE_COMMANDS ||--o| DEVICE_COMMAND_RESULTS : "came to"
  RESIDENTS ||--o{ ACCESS_CARDS : holds
  UNITS ||--o{ ACCESS_CARDS : "are opened for"
  INCIDENTS ||--o{ INCIDENT_CAMERAS : "were seen by"
```

- Events, commands, results and camera notes are append-only.
- `integrations.devices` are machines. `security.devices` are the phones and tablets of guards from Phase 4.
- `security.valid_cards` is the view of cards that open a gate today. It asks who lives in or owns the unit.
- `security.visits` and `security.gate_events` name a person or a reader.

## Phase 9 tables

```mermaid
erDiagram
  SOCIETIES ||--o{ DOCUMENTS : shares
  DOCUMENTS ||--o{ DOCUMENT_VERSIONS : "is kept as"
  DOCUMENT_VERSIONS ||--|| FILES : stores
  SOCIETIES ||--o| RETENTION_PERIODS : "keeps records for"
  NOTIFICATIONS ||--o{ DELIVERIES : "goes out as"
  SOCIETIES ||--o{ TEMPLATES : words
  SOCIETIES ||--o| CHANNEL_SETTINGS : "sends SMS by"
  USERS ||--o{ PHONES : "agrees with"
  USERS ||--o{ PUSH_DEVICES : "is told on"
  SOCIETIES ||--o{ EXPORTS : "is reported in"
  USERS ||--o{ SUBSCRIPTIONS : "hears monthly of"
```

- `documents.files.scan` says whether a file was checked. A trigger queues the check for every new row.
- `communications.push_devices` has no tenant: a device belongs to a person and a sign-in. `service` says whether it is a browser or an app, and `endpoint` is the address or the token. Its policy shows each account only its own people.
- `reporting.exports` keeps its row after the file was deleted.

## Phase 19 tables

```mermaid
erDiagram
  SOCIETIES ||--o| COMMUNITY_SETTINGS : "has rules in"
  UNITS ||--o{ PETS : houses
  USERS ||--o{ ADVERTS : writes
  UNITS ||--o{ ADVERTS : "is offered in"
  ADVERTS ||--o{ ADVERT_PHOTOS : shows
  ADVERTS ||--o{ ADVERT_REPORTS : "is reported in"
  ADVERTS ||--o{ ADVERT_TALKS : "is answered in"
  ADVERT_TALKS ||--o{ ADVERT_MESSAGES : holds
  ADVERT_TALKS ||--o{ REPORTS : "is reported in"
  NOTICES ||--o{ REPORTS : "is reported in"
  USERS ||--o{ BLOCKS : makes
  USERS ||--o{ RULE_ACCEPTANCES : gives
  HELPERS ||--o{ HELPER_RATINGS : "is rated in"
```

- All are in the schema `community`, except `security.helper_ratings`.
- `community.shown_adverts` and `community.current_pets` say what is shown today: nothing changes at midnight.
- `community.blocks` holds who does not want to hear from whom, and `community.rule_acceptances` which version of the house rules somebody agreed to (ADR-0062).
- `iam.former_people` remembers who belonged to a tenant, so that names stay beside what they did. Triggers fill it (ADR-0061).
- The phone number of an advert is sealed, and deleted when it ends. Messages are append-only.
