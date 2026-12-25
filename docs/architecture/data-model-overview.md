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

## Conventions

- UUID keys, `timestamptz` in UTC, money as `bigint` minor units with a currency code.
- Every tenant-owned table has `tenant_id`. Every society-owned table also has `society_id`, tied to
  its tenant by a composite foreign key so a row cannot mix the two.
- Editable rows have an integer `version`. Updates that name a stale version fail with `409`.
- History is kept by dated rows, never by overwriting.
- Later domains are specified in blueprint §5.3 and corrected by `blueprint-review.md`.
