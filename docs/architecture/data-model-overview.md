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

## Conventions

- UUID keys, `timestamptz` in UTC, money as `bigint` minor units with a currency code.
- Every tenant-owned table has `tenant_id`. Every society-owned table also has `society_id`, tied to
  its tenant by a composite foreign key so a row cannot mix the two.
- Editable rows have an integer `version`. Updates that name a stale version fail with `409`.
- History is kept by dated rows, never by overwriting.
- Later domains are specified in blueprint §5.3 and corrected by `blueprint-review.md`.
