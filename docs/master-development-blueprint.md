# CommunityOS — Enterprise Community Management Platform
## Master Development Blueprint for Claude Code Cloud → VS Code + Claude Code

**Document status:** Architecture finalized  
**Product type:** Multi-tenant SaaS + dedicated deployment  
**Primary market:** Residential societies, gated communities, townships, clubs, mixed-use communities and property management companies  
**Initial jurisdiction:** India, with jurisdiction-configurable rules  
**Backend:** Go  
**Database:** PostgreSQL  
**Frontend:** Next.js + TypeScript  
**Mobile:** PWA first; Expo/React Native later  
**Architecture:** Modular monolith + background workers + adapter-based integrations

---

# 0. Instructions for Claude Code

This document is the source of truth for the first implementation. Read it together with `CLAUDE.md` before changing code.

## 0.1 Non-negotiable engineering rules

1. Inspect the repository before implementation. Do not assume it is empty.
2. Do not implement the entire product in one pass.
3. Follow the phase sequence and acceptance criteria in this document.
4. Use a modular monolith initially. Do not create microservices without an approved architecture decision record (ADR).
5. Use PostgreSQL as the authoritative transactional database.
6. Every tenant-owned record must have an explicit tenant boundary. Society-owned records must also have a society boundary.
7. Never rely on frontend hiding for authorization. Every API operation must authorize on the server.
8. Use database transactions for financial postings, bookings, approvals and other multi-record state changes.
9. Do not mutate posted accounting entries. Correct them with reversals and replacement entries.
10. Use migrations. Never make undocumented manual production schema changes.
11. Write tests with every module. A successful build is not proof of completion.
12. Do not leave critical operations as TODOs, mocks or fake-success responses.
13. Use interfaces for external hardware and providers. The core domain must not depend on a specific gate device, payment gateway or messaging vendor.
14. Keep secrets out of source control, logs, fixtures and frontend bundles.
15. Update OpenAPI, developer documentation, runbooks and ADRs when behaviour changes.
16. Do not invent legal or tax rules. Implement configurable rule structures and obtain qualified review for jurisdiction-specific rules.
17. Use UTC for persisted timestamps. Convert to the society's configured timezone for display and business cut-offs.
18. Use integer minor units for money, with explicit currency codes. Never use floating-point values for money.
19. Use stable public identifiers and opaque IDs. Do not expose sequential database IDs.
20. When a phase fails acceptance tests, fix it before moving forward.

## 0.2 Claude Code working protocol

For each phase:

1. Read this document and the relevant module specification.
2. Inspect existing code and identify reusable components.
3. Produce a plan listing files, migrations, endpoints, tests and risks.
4. Wait for human review before high-impact destructive changes.
5. Implement in small vertical slices.
6. Run formatters, static analysis, unit tests and integration tests.
7. Run security and tenant-isolation tests relevant to the change.
8. Update OpenAPI and documentation.
9. Provide a completion report with:
   - implemented scope;
   - migrations added;
   - endpoints added;
   - UI routes added;
   - tests run and results;
   - known limitations;
   - security considerations;
   - follow-up work.
10. Do not mark a phase complete if any mandatory acceptance criterion is unmet.

---

# 1. Product vision and scope

CommunityOS is a configurable community operations platform. It is not merely a maintenance billing app.

It serves:

- apartment associations and housing societies;
- gated communities;
- residential townships;
- mixed residential and commercial developments;
- club and recreation facilities;
- property and facility management companies;
- management companies operating multiple societies.

## 1.1 Core product domains

1. Platform and SaaS administration
2. Reseller and management-company administration
3. Society administration and governance
4. Identity, access and role management
5. Property, ownership and occupancy
6. Resident and household management
7. Main gate and security operations
8. Visitor and delivery management
9. Domestic help and vehicle management
10. Maintenance and work orders
11. Asset and preventive maintenance management
12. Utilities and housekeeping
13. Club management
14. Club membership and facility booking
15. Club restaurant and event operations
16. Society billing and accounting
17. Independent club accounting
18. Procurement and vendor management
19. Staff and HR management
20. Documents and records
21. Notifications and communications
22. Reports and analytics
23. Hardware and third-party integrations
24. Audit, privacy and compliance

## 1.2 Explicit non-goals for the initial release

Do not build these as core MVP dependencies:

- a full CCTV video management system;
- proprietary biometric hardware;
- proprietary ANPR model training;
- a full payroll compliance engine;
- a general-purpose ERP;
- a banking system;
- a general ledger consolidation product for unrelated companies;
- a native mobile app before the PWA is stable.

Integrate with specialist providers through adapters where needed.

---

# 2. Organizational and tenancy model

## 2.1 Hierarchy

```text
CommunityOS Platform
├── SaaS Operations
├── Reseller / Management Company A
│   ├── Society A1
│   │   ├── Buildings / Towers
│   │   ├── Units / Residents
│   │   ├── Departments
│   │   └── Club(s)
│   └── Society A2
└── Reseller / Management Company B
    └── Society B1
```

A platform customer can be a reseller, a management company, or a directly onboarded society. A society may be assigned to a reseller/management company. A management company may manage multiple societies.

## 2.2 Definitions

- `tenant`: commercial and data-isolation boundary for a customer account.
- `organization`: reseller or management company operating one or more societies.
- `society`: community or property association.
- `club`: independently managed operating entity associated with a society.
- `user`: global identity.
- `membership`: a user's relationship with a tenant, society or club.
- `role_assignment`: role granted to a user at a defined scope and time period.

Do not equate a tenant with a society. Do not equate a club with a user role.

## 2.3 Deployment modes

### Shared SaaS

- Shared application cluster.
- Shared PostgreSQL cluster with tenant isolation.
- Shared object storage with tenant-scoped keys and access policies.
- Tenant-aware background jobs.
- Central platform operations.

### Dedicated deployment

- Same application code and migration lineage.
- Dedicated infrastructure and database.
- Dedicated object storage and encryption keys where required.
- Configurable domain, branding, email and integrations.
- Customer-specific backup and retention policy.
- Controlled upgrade channel.
- Deployment manifest records software version and enabled modules.

Do not fork the product for dedicated customers. Use configuration and deployment profiles.

## 2.4 Tenant context

Every authenticated request must resolve:

- user ID;
- tenant ID;
- optional society ID;
- optional club ID;
- active role assignments;
- effective permissions;
- session/device ID;
- request correlation ID.

The client may request a context switch, but the server must validate that the user is actually a member of the requested context.

---

# 3. User types and login workspaces

Use one identity system, not separate authentication databases or password systems per role.

## 3.1 Platform roles

- SaaS super administrator
- SaaS operations administrator
- SaaS support executive
- SaaS finance administrator
- SaaS auditor
- reseller administrator
- reseller support operator
- management-company administrator
- implementation partner

## 3.2 Society administration roles

- society administrator
- president
- secretary
- treasurer
- committee member
- facility manager
- property manager
- estate manager
- internal auditor
- department head

## 3.3 Resident roles

- owner
- co-owner
- tenant
- family member
- authorized occupant
- commercial unit owner
- commercial tenant
- resident guest
- club member

Ownership and occupancy are relationships, not permanent user roles.

## 3.4 Security roles

- main gate guard
- secondary gate guard
- security supervisor
- security manager
- visitor desk operator
- delivery desk operator
- parking operator
- patrol officer
- emergency response operator

## 3.5 Maintenance roles

- maintenance manager
- maintenance supervisor
- electrical technician
- plumbing technician
- lift technician
- HVAC technician
- civil technician
- generator operator
- water plant operator
- fire safety officer
- housekeeping supervisor
- housekeeping employee
- gardener

## 3.6 Club roles

- club administrator
- club manager
- club accountant
- membership executive
- club receptionist
- sports coordinator
- instructor/coach
- gym operator
- swimming pool operator
- restaurant manager
- restaurant employee
- event coordinator

## 3.7 Business roles

- accountant
- billing executive
- collection executive
- auditor
- procurement manager
- purchase approver
- vendor administrator
- vendor employee
- contract manager
- HR manager
- employee
- legal advisor
- insurance coordinator

## 3.8 Multiple roles

A user can simultaneously be a resident, committee treasurer and club member. Role switching changes the workspace, not the identity. All role assignments must be explicit, scoped and auditable.

---

# 4. Recommended technology architecture

## 4.1 Backend

- Go, using a maintained stable release.
- HTTP router: Chi preferred; Gin acceptable if consistently used.
- PostgreSQL driver: pgx.
- SQL generation: sqlc.
- Migrations: golang-migrate or Atlas; choose one and standardize.
- Validation: explicit request/domain validation.
- API documentation: OpenAPI 3.1.
- Authentication: OIDC-compatible architecture; use a proven identity provider or a carefully reviewed first-party implementation.
- Logging: structured JSON with request and tenant correlation.
- Metrics: Prometheus.
- Tracing: OpenTelemetry.
- Background jobs: Redis-backed job queue with retries, dead-letter handling and idempotency.
- Realtime: WebSocket or Server-Sent Events where justified.

Avoid building cryptography, token formats or password algorithms from scratch.

## 4.2 Frontend

- Next.js App Router.
- TypeScript strict mode.
- Tailwind CSS.
- shadcn/ui or equivalent accessible component primitives.
- TanStack Query for server-state management where needed.
- React Hook Form and Zod for form handling.
- OpenAPI-generated API client where practical.
- PWA manifest and service worker.
- Role-aware navigation based on server-provided permissions.

## 4.3 Database and infrastructure

- PostgreSQL primary database.
- Redis for cache, distributed coordination and job queue.
- S3-compatible object storage.
- Docker for local and deployment environments.
- Nginx or Traefik reverse proxy.
- Prometheus and Grafana.
- Centralized structured logs.
- Automated backups and restore drills.

## 4.4 Suggested repository layout

```text
communityos/
├── CLAUDE.md
├── README.md
├── Makefile
├── .env.example
├── docker-compose.yml
├── docs/
│   ├── product/
│   ├── architecture/
│   ├── domains/
│   ├── api/
│   ├── security/
│   ├── operations/
│   ├── decisions/
│   └── runbooks/
├── backend/
│   ├── cmd/
│   │   ├── api/
│   │   ├── worker/
│   │   └── migrate/
│   ├── internal/
│   │   ├── platform/
│   │   ├── tenancy/
│   │   ├── identity/
│   │   ├── authorization/
│   │   ├── organization/
│   │   ├── society/
│   │   ├── property/
│   │   ├── resident/
│   │   ├── security/
│   │   ├── visitor/
│   │   ├── delivery/
│   │   ├── vehicle/
│   │   ├── maintenance/
│   │   ├── asset/
│   │   ├── utility/
│   │   ├── club/
│   │   ├── membership/
│   │   ├── facility/
│   │   ├── booking/
│   │   ├── event/
│   │   ├── restaurant/
│   │   ├── finance/
│   │   ├── accounting/
│   │   ├── procurement/
│   │   ├── vendor/
│   │   ├── hr/
│   │   ├── document/
│   │   ├── notification/
│   │   ├── integration/
│   │   ├── reporting/
│   │   └── audit/
│   ├── migrations/
│   ├── queries/
│   ├── api/
│   └── tests/
├── frontend/
│   └── apps/
│       └── web/
│           ├── app/
│           ├── components/
│           ├── features/
│           ├── hooks/
│           ├── lib/
│           ├── services/
│           └── types/
├── workers/
├── integrations/
│   ├── payment/
│   ├── messaging/
│   ├── access_control/
│   ├── rfid/
│   ├── anpr/
│   ├── cctv_vms/
│   ├── attendance/
│   └── iot/
├── infrastructure/
│   ├── docker/
│   ├── nginx/
│   ├── monitoring/
│   ├── backup/
│   └── deployment/
└── tests/
    ├── e2e/
    ├── security/
    ├── load/
    └── contract/
```

## 4.5 Module internal structure

Use a consistent pattern:

```text
internal/<module>/
├── domain/
│   ├── entity.go
│   ├── value_objects.go
│   ├── errors.go
│   └── policy.go
├── application/
│   ├── commands.go
│   ├── queries.go
│   └── service.go
├── ports/
│   ├── repository.go
│   └── integrations.go
├── adapters/
│   ├── postgres/
│   └── http/
└── module_test.go
```

Do not force this exact structure where a small module does not need every directory, but keep domain logic separate from transport and persistence.

---

# 5. PostgreSQL data model

## 5.1 Global database rules

- UUID primary keys.
- `timestamptz` for timestamps.
- UTC storage.
- ISO currency codes.
- Monetary values stored as `bigint` minor units or fixed-precision `numeric` with a documented policy. Prefer `bigint` minor units for transactional amounts.
- Explicit tenant and society columns.
- Composite tenant-aware foreign keys where practical.
- Unique constraints include the appropriate tenant scope.
- Soft deletion only for records where restoration is meaningful.
- Historical tables for ownership, occupancy, membership and role assignments.
- Immutable accounting postings after posting.
- Audit log for sensitive state changes.
- RLS as defense in depth, not as a substitute for application authorization.

## 5.2 Schema namespaces

Use PostgreSQL schemas to organize domains, not to imply that schemas alone provide tenant isolation.

Recommended namespaces:

```text
platform
identity
iam
organization
property
resident
security
maintenance
club
finance
procurement
hr
documents
communications
integrations
audit
reporting
```

## 5.3 Core table catalogue

### Platform and tenancy

- `platform.tenants`
- `platform.organizations`
- `platform.tenant_organization_links`
- `platform.societies`
- `platform.deployment_profiles`
- `platform.subscription_plans`
- `platform.subscriptions`
- `platform.subscription_entitlements`
- `platform.usage_counters`
- `platform.tenant_domains`

### Identity and authorization

- `identity.users`
- `identity.user_emails`
- `identity.user_phones`
- `identity.credentials`
- `identity.sessions`
- `identity.refresh_tokens`
- `identity.mfa_factors`
- `identity.recovery_codes`
- `identity.devices`
- `iam.roles`
- `iam.permissions`
- `iam.role_permissions`
- `iam.role_assignments`
- `iam.role_assignment_scopes`
- `iam.authorization_policies`

### Organization and property

- `organization.departments`
- `organization.designations`
- `organization.committees`
- `organization.committee_members`
- `organization.meetings`
- `organization.meeting_agendas`
- `organization.meeting_minutes`
- `organization.resolutions`
- `organization.notices`
- `property.buildings`
- `property.floors`
- `property.units`
- `property.unit_types`
- `property.unit_ownerships`
- `property.occupancy_records`
- `property.move_requests`
- `property.parking_slots`

### Residents

- `resident.households`
- `resident.household_members`
- `resident.resident_profiles`
- `resident.emergency_contacts`
- `resident.verification_records`
- `resident.consents`
- `resident.resident_vehicles`
- `resident.domestic_workers`
- `resident.domestic_worker_employments`

### Security and gate

- `security.gates`
- `security.guard_profiles`
- `security.shift_templates`
- `security.guard_shifts`
- `security.shift_handover_logs`
- `security.patrol_routes`
- `security.patrol_checkpoints`
- `security.patrol_events`
- `security.incidents`
- `security.incident_attachments`
- `security.blacklist_entries`
- `security.device_registry`
- `security.device_events`
- `security.offline_sync_batches`
- `security.emergency_overrides`

### Visitors and deliveries

- `security.visitors`
- `security.visitor_passes`
- `security.visitor_pass_guests`
- `security.visitor_events`
- `security.visitor_approvals`
- `security.deliveries`
- `security.delivery_events`
- `security.delivery_handover`
- `security.temporary_access_passes`

### Maintenance and assets

- `maintenance.categories`
- `maintenance.tickets`
- `maintenance.ticket_comments`
- `maintenance.ticket_attachments`
- `maintenance.ticket_assignments`
- `maintenance.sla_policies`
- `maintenance.sla_events`
- `maintenance.work_orders`
- `maintenance.work_order_tasks`
- `maintenance.work_logs`
- `maintenance.assets`
- `maintenance.asset_categories`
- `maintenance.asset_documents`
- `maintenance.asset_meter_readings`
- `maintenance.maintenance_plans`
- `maintenance.maintenance_schedule_runs`
- `maintenance.inspections`
- `maintenance.inspection_results`
- `maintenance.spare_parts`
- `maintenance.stock_movements`
- `maintenance.amc_contracts`
- `maintenance.warranties`

### Club and facilities

- `club.clubs`
- `club.club_departments`
- `club.membership_plans`
- `club.memberships`
- `club.membership_members`
- `club.membership_status_history`
- `club.member_access_cards`
- `club.facilities`
- `club.facility_resources`
- `club.facility_operating_hours`
- `club.facility_slots`
- `club.booking_policies`
- `club.bookings`
- `club.booking_guests`
- `club.booking_status_history`
- `club.facility_checkins`
- `club.waitlist_entries`
- `club.events`
- `club.event_registrations`
- `club.classes`
- `club.class_sessions`
- `club.class_attendance`
- `club.restaurant_menus`
- `club.restaurant_menu_items`
- `club.restaurant_orders`
- `club.restaurant_order_items`
- `club.restaurant_tables`
- `club.restaurant_reservations`

### Finance and accounting

- `finance.legal_entities`
- `finance.accounting_books`
- `finance.fiscal_years`
- `finance.accounting_periods`
- `finance.chart_of_accounts`
- `finance.cost_centres`
- `finance.funds`
- `finance.tax_codes`
- `finance.charge_types`
- `finance.billing_rules`
- `finance.billing_cycles`
- `finance.invoices`
- `finance.invoice_lines`
- `finance.credit_notes`
- `finance.debit_notes`
- `finance.payments`
- `finance.payment_allocations`
- `finance.refunds`
- `finance.receipts`
- `finance.journals`
- `finance.journal_entries`
- `finance.journal_lines`
- `finance.bank_accounts`
- `finance.bank_transactions`
- `finance.bank_reconciliations`
- `finance.expenses`
- `finance.expense_lines`
- `finance.budgets`
- `finance.budget_lines`
- `finance.approval_requests`
- `finance.approval_actions`
- `finance.payment_gateway_events`

**Accounting boundary:** society and club must have separate `legal_entity_id`/`accounting_book_id` and separate books. A shared platform payment gateway does not mean shared accounting. If a resident pays a club invoice through the society app, record the payment against the correct club receivable and book, then record any settlement/clearing relationship explicitly.

### Procurement, vendors and HR

- `procurement.vendors`
- `procurement.vendor_contacts`
- `procurement.vendor_documents`
- `procurement.contracts`
- `procurement.contract_renewals`
- `procurement.purchase_requisitions`
- `procurement.quotation_requests`
- `procurement.quotations`
- `procurement.purchase_orders`
- `procurement.goods_receipts`
- `procurement.vendor_invoices`
- `hr.employees`
- `hr.employee_documents`
- `hr.departments`
- `hr.designations`
- `hr.shift_rosters`
- `hr.attendance_events`
- `hr.attendance_summaries`
- `hr.leave_types`
- `hr.leave_requests`
- `hr.payroll_runs`
- `hr.payroll_records`

### Documents, communication and audit

- `documents.files`
- `documents.document_records`
- `documents.document_versions`
- `documents.document_permissions`
- `documents.document_access_events`
- `communications.notification_templates`
- `communications.notifications`
- `communications.notification_deliveries`
- `communications.announcements`
- `communications.announcement_targets`
- `communications.message_preferences`
- `integrations.provider_connections`
- `integrations.webhook_events`
- `integrations.outbox_events`
- `integrations.idempotency_keys`
- `audit.audit_events`
- `audit.security_events`
- `audit.data_access_events`
- `reporting.report_jobs`
- `reporting.report_schedules`
- `reporting.export_records`

## 5.4 Foundational SQL migration

The following is the initial foundation migration. Claude Code must extend it into ordered, reviewed migrations for every domain. Do not try to place the entire product schema into one migration.

```sql
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE SCHEMA IF NOT EXISTS platform;
CREATE SCHEMA IF NOT EXISTS identity;
CREATE SCHEMA IF NOT EXISTS iam;
CREATE SCHEMA IF NOT EXISTS organization;
CREATE SCHEMA IF NOT EXISTS property;
CREATE SCHEMA IF NOT EXISTS resident;
CREATE SCHEMA IF NOT EXISTS security;
CREATE SCHEMA IF NOT EXISTS maintenance;
CREATE SCHEMA IF NOT EXISTS club;
CREATE SCHEMA IF NOT EXISTS finance;
CREATE SCHEMA IF NOT EXISTS procurement;
CREATE SCHEMA IF NOT EXISTS hr;
CREATE SCHEMA IF NOT EXISTS documents;
CREATE SCHEMA IF NOT EXISTS communications;
CREATE SCHEMA IF NOT EXISTS integrations;
CREATE SCHEMA IF NOT EXISTS audit;
CREATE SCHEMA IF NOT EXISTS reporting;

CREATE TABLE platform.tenants (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code text NOT NULL UNIQUE,
    name text NOT NULL,
    tenant_type text NOT NULL CHECK (
        tenant_type IN ('direct_customer', 'reseller', 'management_company')
    ),
    status text NOT NULL DEFAULT 'provisioning' CHECK (
        status IN ('provisioning', 'active', 'suspended', 'closed')
    ),
    timezone text NOT NULL DEFAULT 'Asia/Kolkata',
    default_currency char(3) NOT NULL DEFAULT 'INR',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE platform.organizations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    name text NOT NULL,
    organization_type text NOT NULL CHECK (
        organization_type IN ('reseller', 'management_company')
    ),
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, name)
);

CREATE TABLE platform.societies (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    organization_id uuid,
    code text NOT NULL,
    name text NOT NULL,
    registered_name text,
    registration_number text,
    jurisdiction_code text NOT NULL DEFAULT 'IN-WB',
    timezone text NOT NULL DEFAULT 'Asia/Kolkata',
    currency char(3) NOT NULL DEFAULT 'INR',
    address jsonb NOT NULL DEFAULT '{}'::jsonb,
    settings jsonb NOT NULL DEFAULT '{}'::jsonb,
    status text NOT NULL DEFAULT 'onboarding' CHECK (
        status IN ('onboarding', 'active', 'suspended', 'archived')
    ),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, code),
    FOREIGN KEY (tenant_id, organization_id)
        REFERENCES platform.organizations(tenant_id, id)
);

CREATE TABLE identity.users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    public_id text NOT NULL UNIQUE,
    display_name text NOT NULL,
    primary_email citext,
    primary_phone text,
    status text NOT NULL DEFAULT 'pending' CHECK (
        status IN ('pending', 'active', 'locked', 'suspended', 'deleted')
    ),
    email_verified_at timestamptz,
    phone_verified_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX users_email_unique_ci
    ON identity.users (lower(primary_email))
    WHERE primary_email IS NOT NULL;

CREATE TABLE identity.credentials (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    credential_type text NOT NULL CHECK (
        credential_type IN ('password', 'external_oidc')
    ),
    password_hash text,
    provider text,
    provider_subject text,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_changed_at timestamptz,
    CHECK (
        (credential_type = 'password' AND password_hash IS NOT NULL)
        OR
        (credential_type = 'external_oidc' AND provider IS NOT NULL
         AND provider_subject IS NOT NULL)
    )
);

CREATE TABLE identity.sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    device_id uuid,
    refresh_token_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    last_seen_at timestamptz,
    ip_address inet,
    user_agent text
);

CREATE TABLE iam.roles (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code text NOT NULL UNIQUE,
    name text NOT NULL,
    description text,
    is_system_role boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE iam.permissions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code text NOT NULL UNIQUE,
    resource text NOT NULL,
    action text NOT NULL,
    description text
);

CREATE TABLE iam.role_permissions (
    role_id uuid NOT NULL REFERENCES iam.roles(id),
    permission_id uuid NOT NULL REFERENCES iam.permissions(id),
    PRIMARY KEY (role_id, permission_id)
);

CREATE TABLE iam.role_assignments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    society_id uuid,
    club_id uuid,
    role_id uuid NOT NULL REFERENCES iam.roles(id),
    scope_type text NOT NULL CHECK (
        scope_type IN ('platform', 'tenant', 'society', 'department',
                       'building', 'unit', 'gate', 'club', 'facility',
                       'assigned_resource')
    ),
    scope_id uuid,
    valid_from timestamptz NOT NULL DEFAULT now(),
    valid_until timestamptz,
    status text NOT NULL DEFAULT 'active' CHECK (
        status IN ('active', 'suspended', 'revoked')
    ),
    granted_by uuid REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (valid_until IS NULL OR valid_until > valid_from)
);

CREATE TABLE property.buildings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    society_id uuid NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (tenant_id, society_id, code),
    FOREIGN KEY (tenant_id, society_id)
        REFERENCES platform.societies(tenant_id, id)
);

CREATE TABLE property.floors (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    building_id uuid NOT NULL,
    floor_number integer NOT NULL,
    name text,
    UNIQUE (tenant_id, society_id, building_id, id),
    UNIQUE (tenant_id, society_id, building_id, floor_number),
    FOREIGN KEY (tenant_id, society_id, building_id)
        REFERENCES property.buildings(tenant_id, society_id, id)
);

CREATE TABLE property.units (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    building_id uuid NOT NULL,
    floor_id uuid,
    unit_code text NOT NULL,
    unit_type text NOT NULL,
    area_sq_m numeric(12,2),
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (tenant_id, society_id, unit_code),
    FOREIGN KEY (tenant_id, society_id, building_id)
        REFERENCES property.buildings(tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, building_id, floor_id)
        REFERENCES property.floors(tenant_id, society_id, building_id, id)
);

CREATE TABLE property.unit_ownerships (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    owner_user_id uuid NOT NULL REFERENCES identity.users(id),
    ownership_share numeric(7,4),
    valid_from date NOT NULL,
    valid_until date,
    verification_status text NOT NULL DEFAULT 'pending',
    document_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (valid_until IS NULL OR valid_until >= valid_from),
    FOREIGN KEY (tenant_id, society_id, unit_id)
        REFERENCES property.units(tenant_id, society_id, id)
);

CREATE TABLE property.occupancy_records (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    primary_contact_user_id uuid REFERENCES identity.users(id),
    occupancy_type text NOT NULL CHECK (
        occupancy_type IN ('owner_occupied', 'rented', 'vacant', 'commercial')
    ),
    valid_from date NOT NULL,
    valid_until date,
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (valid_until IS NULL OR valid_until >= valid_from),
    FOREIGN KEY (tenant_id, society_id, unit_id)
        REFERENCES property.units(tenant_id, society_id, id)
);

CREATE TABLE resident.household_members (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    relationship text,
    access_status text NOT NULL DEFAULT 'active',
    valid_from date NOT NULL,
    valid_until date,
    FOREIGN KEY (tenant_id, society_id, unit_id)
        REFERENCES property.units(tenant_id, society_id, id)
);

CREATE TABLE security.gates (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    gate_type text NOT NULL DEFAULT 'vehicle_and_pedestrian',
    status text NOT NULL DEFAULT 'active',
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (tenant_id, society_id, code),
    FOREIGN KEY (tenant_id, society_id)
        REFERENCES platform.societies(tenant_id, id)
);

CREATE TABLE security.visitors (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    full_name text NOT NULL,
    phone_ciphertext bytea,
    phone_lookup_hash bytea,
    identity_type text,
    identity_reference_ciphertext bytea,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id)
        REFERENCES platform.societies(tenant_id, id)
);

CREATE TABLE security.visitor_passes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    visitor_id uuid NOT NULL,
    host_unit_id uuid NOT NULL,
    invited_by_user_id uuid REFERENCES identity.users(id),
    approved_by_user_id uuid REFERENCES identity.users(id),
    pass_type text NOT NULL,
    status text NOT NULL DEFAULT 'pending',
    valid_from timestamptz NOT NULL,
    valid_until timestamptz NOT NULL,
    qr_token_hash bytea NOT NULL,
    max_entries integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (valid_until > valid_from),
    CHECK (max_entries > 0),
    FOREIGN KEY (tenant_id, society_id, visitor_id)
        REFERENCES security.visitors(tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, host_unit_id)
        REFERENCES property.units(tenant_id, society_id, id)
);

CREATE TABLE security.visitor_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    visitor_pass_id uuid NOT NULL,
    gate_id uuid NOT NULL,
    event_type text NOT NULL CHECK (
        event_type IN ('entry', 'exit', 'rejected', 'override', 'verification_failed')
    ),
    occurred_at timestamptz NOT NULL DEFAULT now(),
    operator_user_id uuid REFERENCES identity.users(id),
    device_id uuid,
    notes text,
    FOREIGN KEY (tenant_id, society_id, visitor_pass_id)
        REFERENCES security.visitor_passes(tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, gate_id)
        REFERENCES security.gates(tenant_id, society_id, id)
);

CREATE TABLE maintenance.tickets (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    ticket_number text NOT NULL,
    unit_id uuid,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    category_id uuid,
    title text NOT NULL,
    description text NOT NULL,
    priority text NOT NULL DEFAULT 'normal',
    status text NOT NULL DEFAULT 'open',
    assigned_department_id uuid,
    assigned_to_user_id uuid REFERENCES identity.users(id),
    due_at timestamptz,
    closed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, ticket_number),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id)
        REFERENCES property.units(tenant_id, society_id, id)
);

CREATE TABLE maintenance.assets (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    asset_code text NOT NULL,
    name text NOT NULL,
    category_id uuid,
    location_description text,
    manufacturer text,
    model text,
    serial_number text,
    installed_on date,
    warranty_until date,
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, asset_code),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id)
        REFERENCES platform.societies(tenant_id, id)
);

CREATE TABLE club.clubs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    status text NOT NULL DEFAULT 'active',
    accounting_book_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (tenant_id, society_id, code),
    FOREIGN KEY (tenant_id, society_id)
        REFERENCES platform.societies(tenant_id, id)
);

CREATE TABLE club.facilities (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    capacity integer,
    booking_required boolean NOT NULL DEFAULT true,
    status text NOT NULL DEFAULT 'active',
    UNIQUE (tenant_id, society_id, club_id, id),
    UNIQUE (tenant_id, society_id, club_id, code),
    FOREIGN KEY (tenant_id, society_id, club_id)
        REFERENCES club.clubs(tenant_id, society_id, id)
);

CREATE TABLE club.facility_slots (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    facility_id uuid NOT NULL,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    capacity integer NOT NULL DEFAULT 1,
    status text NOT NULL DEFAULT 'available',
    CHECK (ends_at > starts_at),
    FOREIGN KEY (tenant_id, society_id, club_id, facility_id)
        REFERENCES club.facilities(tenant_id, society_id, club_id, id)
);

CREATE TABLE club.bookings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    facility_id uuid NOT NULL,
    slot_id uuid NOT NULL,
    member_user_id uuid NOT NULL REFERENCES identity.users(id),
    status text NOT NULL DEFAULT 'pending',
    guest_count integer NOT NULL DEFAULT 0,
    amount_minor bigint NOT NULL DEFAULT 0,
    currency char(3) NOT NULL DEFAULT 'INR',
    idempotency_key text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, club_id, idempotency_key),
    CHECK (guest_count >= 0),
    CHECK (amount_minor >= 0),
    FOREIGN KEY (tenant_id, society_id, club_id, facility_id)
        REFERENCES club.facilities(tenant_id, society_id, club_id, id),
    FOREIGN KEY (tenant_id, society_id, club_id, facility_id, slot_id)
        REFERENCES club.facility_slots(tenant_id, society_id, club_id, facility_id, id)
);

CREATE TABLE finance.legal_entities (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid,
    club_id uuid,
    legal_name text NOT NULL,
    registration_number text,
    tax_registration_number text,
    currency char(3) NOT NULL DEFAULT 'INR',
    status text NOT NULL DEFAULT 'active',
    CHECK (society_id IS NOT NULL OR club_id IS NOT NULL),
    UNIQUE (tenant_id, id)
);

CREATE TABLE finance.accounting_books (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    legal_entity_id uuid NOT NULL REFERENCES finance.legal_entities(id),
    code text NOT NULL,
    name text NOT NULL,
    currency char(3) NOT NULL DEFAULT 'INR',
    status text NOT NULL DEFAULT 'active',
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, legal_entity_id, code)
);

CREATE TABLE finance.chart_of_accounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    accounting_book_id uuid NOT NULL REFERENCES finance.accounting_books(id),
    account_code text NOT NULL,
    account_name text NOT NULL,
    account_type text NOT NULL CHECK (
        account_type IN ('asset', 'liability', 'equity', 'income', 'expense')
    ),
    parent_account_id uuid,
    is_control_account boolean NOT NULL DEFAULT false,
    is_active boolean NOT NULL DEFAULT true,
    UNIQUE (tenant_id, accounting_book_id, account_code),
    UNIQUE (tenant_id, accounting_book_id, id),
    FOREIGN KEY (tenant_id, accounting_book_id, parent_account_id)
        REFERENCES finance.chart_of_accounts(tenant_id, accounting_book_id, id)
);

CREATE TABLE finance.fiscal_years (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    accounting_book_id uuid NOT NULL REFERENCES finance.accounting_books(id),
    name text NOT NULL,
    starts_on date NOT NULL,
    ends_on date NOT NULL,
    status text NOT NULL DEFAULT 'open',
    CHECK (ends_on >= starts_on),
    UNIQUE (tenant_id, accounting_book_id, id)
);

CREATE TABLE finance.accounting_periods (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    accounting_book_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    period_number integer NOT NULL,
    starts_on date NOT NULL,
    ends_on date NOT NULL,
    status text NOT NULL DEFAULT 'open',
    CHECK (ends_on >= starts_on),
    UNIQUE (tenant_id, accounting_book_id, fiscal_year_id, period_number),
    FOREIGN KEY (tenant_id, accounting_book_id, fiscal_year_id)
        REFERENCES finance.fiscal_years(tenant_id, accounting_book_id, id)
);

CREATE TABLE finance.journals (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    accounting_book_id uuid NOT NULL REFERENCES finance.accounting_books(id),
    journal_number text NOT NULL,
    source_type text NOT NULL,
    source_id uuid,
    posting_date date NOT NULL,
    status text NOT NULL DEFAULT 'draft',
    narration text,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    posted_by uuid REFERENCES identity.users(id),
    posted_at timestamptz,
    reversal_of_journal_id uuid REFERENCES finance.journals(id),
    UNIQUE (tenant_id, accounting_book_id, journal_number),
    UNIQUE (tenant_id, accounting_book_id, id)
);

CREATE TABLE finance.journal_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    accounting_book_id uuid NOT NULL,
    journal_id uuid NOT NULL,
    line_number integer NOT NULL,
    account_id uuid NOT NULL,
    debit_minor bigint NOT NULL DEFAULT 0,
    credit_minor bigint NOT NULL DEFAULT 0,
    currency char(3) NOT NULL DEFAULT 'INR',
    description text,
    CHECK (debit_minor >= 0 AND credit_minor >= 0),
    CHECK (NOT (debit_minor > 0 AND credit_minor > 0)),
    UNIQUE (tenant_id, accounting_book_id, journal_id, line_number),
    FOREIGN KEY (tenant_id, accounting_book_id, journal_id)
        REFERENCES finance.journals(tenant_id, accounting_book_id, id),
    FOREIGN KEY (tenant_id, accounting_book_id, account_id)
        REFERENCES finance.chart_of_accounts(tenant_id, accounting_book_id, id)
);

CREATE TABLE finance.invoices (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid,
    club_id uuid,
    accounting_book_id uuid NOT NULL REFERENCES finance.accounting_books(id),
    invoice_number text NOT NULL,
    customer_user_id uuid REFERENCES identity.users(id),
    issue_date date NOT NULL,
    due_date date NOT NULL,
    currency char(3) NOT NULL DEFAULT 'INR',
    subtotal_minor bigint NOT NULL,
    tax_minor bigint NOT NULL DEFAULT 0,
    total_minor bigint NOT NULL,
    status text NOT NULL DEFAULT 'draft',
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (total_minor >= 0),
    CHECK (due_date >= issue_date),
    CHECK (society_id IS NOT NULL OR club_id IS NOT NULL),
    UNIQUE (tenant_id, accounting_book_id, invoice_number)
);

CREATE TABLE finance.payments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    accounting_book_id uuid NOT NULL REFERENCES finance.accounting_books(id),
    payer_user_id uuid REFERENCES identity.users(id),
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    currency char(3) NOT NULL,
    method text NOT NULL,
    provider_reference text,
    idempotency_key text NOT NULL,
    status text NOT NULL DEFAULT 'initiated',
    received_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, accounting_book_id, idempotency_key)
);

CREATE TABLE finance.payment_allocations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    accounting_book_id uuid NOT NULL,
    payment_id uuid NOT NULL,
    invoice_id uuid NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, accounting_book_id, payment_id)
        REFERENCES finance.payments(tenant_id, accounting_book_id, id),
    FOREIGN KEY (tenant_id, accounting_book_id, invoice_id)
        REFERENCES finance.invoices(tenant_id, accounting_book_id, id)
);

CREATE TABLE integrations.idempotency_keys (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    key text NOT NULL,
    operation text NOT NULL,
    request_hash bytea NOT NULL,
    response_status integer,
    response_body jsonb,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, operation, key)
);

CREATE TABLE integrations.outbox_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    aggregate_type text NOT NULL,
    aggregate_id uuid NOT NULL,
    event_type text NOT NULL,
    payload jsonb NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz,
    attempts integer NOT NULL DEFAULT 0
);

CREATE TABLE audit.audit_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid,
    society_id uuid,
    actor_user_id uuid REFERENCES identity.users(id),
    action text NOT NULL,
    resource_type text NOT NULL,
    resource_id uuid,
    outcome text NOT NULL,
    request_id text,
    ip_address inet,
    user_agent text,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    occurred_at timestamptz NOT NULL DEFAULT now()
);
```

**Migration notes:**

- Add `citext` extension if using `citext`; otherwise remove the type and use the case-insensitive index as shown.
- Review every composite foreign key and ensure referenced unique constraints exist.
- Add RLS policies only after tenant context propagation is designed and tested.
- Add `tenant_id`/`society_id` consistently to all relevant domain tables.
- Add indexes based on real query plans, not guesses.
- Add immutable-posting enforcement through service logic and database triggers where appropriate.
- Journal balancing must be enforced inside a posting transaction. A normal row-level `CHECK` cannot validate the sum of multiple journal lines.
- Add exclusion constraints or transactional locking for facility reservations. Capacity-based bookings require a transaction that locks the slot/capacity row and verifies remaining capacity.
- Add data encryption for identity fields that require confidentiality. Store keyed hashes separately for lookup where needed.
- Use a separate migration for each domain and keep migrations reversible where practical.

## 5.5 Required financial invariants

For every posted journal:

- at least two lines;
- total debit equals total credit;
- no negative debit or credit;
- each line references an account in the same accounting book;
- posting date belongs to an open accounting period;
- posted journal cannot be edited or deleted;
- reversal references the original journal;
- all money uses the accounting book's currency policy;
- source document and posting are traceable;
- duplicate posting is prevented by idempotency and source uniqueness.

Example accounting flow for a collected maintenance invoice:

```text
Invoice raised:
  Debit  Resident Receivable
  Credit Maintenance Income

Payment received:
  Debit  Bank / Payment Clearing
  Credit Resident Receivable

Gateway settlement:
  Debit  Bank
  Debit  Gateway Fee Expense
  Credit Payment Clearing
```

Society and club journals must never be mixed in the same accounting book.

---

# 6. RBAC and authorization model

## 6.1 Permission naming

Use `domain.resource.action` names, for example:

```text
society.notice.create
society.notice.publish
property.unit.view
property.ownership.verify
resident.profile.view
visitor.pass.create
visitor.pass.approve
visitor.entry.record
visitor.exit.record
security.incident.manage
maintenance.ticket.create
maintenance.ticket.assign
maintenance.ticket.close
maintenance.asset.manage
club.membership.manage
club.booking.create
club.booking.approve
club.booking.checkin
club.accounting.view
finance.invoice.create
finance.invoice.approve
finance.payment.record
finance.journal.post
finance.report.export
procurement.purchase_order.approve
hr.employee.manage
documents.document.download
audit.event.view
```

## 6.2 Scope types

- platform
- tenant
- society
- department
- building
- unit
- gate
- club
- facility
- assigned resource

The permission evaluator must combine role grants, resource scope, active membership, record state, delegation and any explicit deny policy.

## 6.3 Default role-permission matrix

Legend: **F** = full within assigned scope; **A** = approve; **C** = create/update own or assigned records; **V** = view; **—** = no default access. All grants remain subject to resource scope and policy.

| Capability | Society admin | President | Secretary | Treasurer | Resident | Guard | Maint. mgr | Technician | Club mgr | Accountant |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Society settings | F | V | V | V | — | — | — | — | — | — |
| Committee and resolutions | F | A | F | V | V | — | — | — | — | — |
| Property records | F | V | V | V | Own | Limited | Limited | — | — | V |
| Resident directory | F | V | V | — | Limited | Gate-minimum | Assigned | — | Member-minimum | — |
| Visitor invitations | F | — | — | — | Own | — | — | — | Member scope | — |
| Gate entry/exit | V | — | — | — | — | F | — | — | — | — |
| Security incidents | F | V | V | — | Own report | C | — | — | — | — |
| Maintenance tickets | F | V | V | V | Own | C if allowed | F | Assigned | Facility scope | — |
| Asset management | F | V | — | V | — | — | F | Assigned | Club assets | — |
| Club memberships | Club scope | — | — | V | Own | Check only | — | — | F | Club finance |
| Facility bookings | Society oversight | — | — | V | Own | Check-in only | — | — | F | Club finance |
| Society accounting | Configured | V | V | F | Own bills | — | — | — | — | F |
| Club accounting | No default | — | — | — | Own charges | — | — | — | F | Club book |
| Procurement | F | A if policy | V | A financial | — | — | Request | — | Club scope | V |
| HR | F | V aggregate | — | V payroll aggregate | — | Own shift | Department | Own profile | Club staff | Payroll scope |
| Audit logs | Scoped | V summary | V summary | Finance scope | Own access | Own events | Department | Own events | Club scope | Finance scope |

Do not assign the entire table directly as hardcoded role logic. Seed role templates and store permissions and scope assignments in the database.

## 6.4 Special separation-of-duties rules

- A user who creates a payment adjustment should not approve the same adjustment by default.
- A journal preparer should not post their own journal above configurable thresholds.
- A vendor creator should not be the only approver of vendor bank detail changes.
- A guard may record a security override but cannot silently erase the event.
- A maintenance technician may complete assigned work but cannot approve their own high-value purchase requisition.
- A club manager may approve bookings but should not automatically have society accounting access.
- A society treasurer should not automatically have club accounting access.
- Super-admin support access to customer data must be time-limited, reason-coded and audited.

---

# 7. Functional module specifications

## 7.1 Platform administration

Capabilities:

- tenant onboarding and suspension;
- reseller and management-company registration;
- tenant hierarchy;
- plans and entitlements;
- subscription lifecycle;
- usage tracking;
- domain and branding settings;
- dedicated deployment registration;
- support access with approval;
- platform audit and health.

Acceptance:
- a tenant can be onboarded without code changes;
- a society can be linked to the correct management organization;
- suspension blocks new business operations while preserving records;
- tenant usage is measured accurately;
- support access is explicitly authorized and logged.

## 7.2 Society administration and governance

Capabilities:

- society profile and jurisdiction;
- buildings, blocks, floors and units;
- committee members and tenure;
- meetings, agendas, minutes and resolutions;
- notices and acknowledgements;
- policies and bylaws;
- approvals and delegations;
- move-in/move-out and NOC workflow.

Acceptance:
- historical committee terms are retained;
- a resolution can be drafted, reviewed, approved and published;
- only authorized roles can publish society-wide notices;
- unit changes preserve historical ownership and occupancy.

## 7.3 Resident and household management

Capabilities:

- owner/co-owner records;
- tenant and occupant records;
- household and family access;
- identity verification;
- emergency contacts;
- resident vehicles;
- domestic help association;
- move-in and move-out;
- resident directory privacy controls.

Acceptance:
- one user can belong to multiple units and societies;
- one unit can have multiple owners and occupants over time;
- former occupants lose active access when the occupancy ends;
- private identity documents are only visible to authorized users.

## 7.4 Gate and visitor management

Capabilities:

- walk-in visitor registration;
- pre-approved invitations;
- QR and OTP validation;
- host approval;
- visitor entry and exit;
- cross-gate validation;
- group visitors;
- recurring visitor passes;
- deliveries and courier handover;
- domestic help attendance;
- vehicle registration;
- guard shifts;
- incidents and emergency override;
- offline gate mode.

Acceptance:
- expired, revoked and already-consumed single-use passes are rejected;
- pass validation is atomic under concurrent scans;
- every entry, exit and override creates an immutable event;
- resident contact details are masked unless required;
- offline events synchronize without duplication;
- an offline device cannot invent an online approval;
- a guard can only access assigned gate/society scope.

## 7.5 Maintenance and facility management

Capabilities:

- ticket categories and priorities;
- SLA policies;
- department and technician assignment;
- comments and attachments;
- escalation;
- work orders and checklists;
- parts and materials;
- preventive maintenance;
- equipment registry;
- AMC and warranty;
- inspection and service history;
- utility readings;
- housekeeping schedules.

Acceptance:
- ticket transitions follow the state machine;
- SLA timers use society timezone and configured working calendars;
- every assignment and status change is audited;
- technicians see only assigned work;
- asset maintenance history remains available after asset retirement.

## 7.6 Club management

Club is a separately managed module with separate accounting books.

Capabilities:

- multiple clubs per society;
- membership categories and plans;
- individual/family/corporate membership;
- membership approval and renewal;
- suspension and expiry;
- member QR identity;
- facility and resource management;
- time slots and capacity;
- booking, cancellation and refund;
- guest access;
- waiting lists;
- check-in;
- events and classes;
- restaurant/cafeteria;
- club staff and vendor operations;
- club revenue, expenses and reports.

Acceptance:
- club membership does not automatically grant society administration rights;
- club financial reports exclude society transactions;
- facility capacity cannot be exceeded;
- concurrent bookings cannot overbook a slot;
- cancellation/refund policy is applied consistently;
- club revenue posts to the club's accounting book.

## 7.7 Society finance and accounting

Capabilities:

- configurable charge heads;
- area-based/fixed/variable billing;
- billing cycles;
- invoice approval and publication;
- payment gateway, UPI, bank, cheque and cash recording;
- allocation and receipts;
- late fees and interest;
- expenses and vendor payments;
- bank reconciliation;
- budgets;
- chart of accounts;
- double-entry journal;
- financial statements;
- audit exports.

Acceptance:
- all posted journals balance;
- payment webhooks are idempotent;
- allocation cannot exceed unapplied payment;
- refunds are represented with proper reversal/credit entries;
- closed accounting periods reject normal postings;
- reports reconcile to posted ledger data.

## 7.8 Procurement and vendor management

Capabilities:

- vendor onboarding and due diligence;
- vendor documents;
- contracts and renewals;
- purchase requisitions;
- RFQ and quotations;
- comparative statements;
- purchase orders;
- goods receipt;
- vendor invoice;
- approval workflows;
- vendor performance.

Acceptance:
- purchase approval thresholds are configurable;
- vendor access is limited to that vendor's records and assigned work;
- contract expiry reminders are generated;
- changes to vendor payment details are approved and audited.

## 7.9 HR and workforce

Capabilities:

- employee profiles;
- department/designation;
- staff documents;
- attendance;
- roster and shifts;
- leave;
- payroll records and export;
- employee self-service;
- access revocation on separation.

Acceptance:
- attendance events are traceable to a device or operator;
- employees see only their own permitted data;
- termination revokes active sessions and assignments;
- payroll data is restricted to authorized HR/finance users.

## 7.10 Documents and communications

Capabilities:

- S3-compatible storage;
- versioning;
- metadata;
- document classification;
- role/scope permissions;
- signed downloads;
- retention;
- announcements;
- email, SMS, WhatsApp and push adapters;
- delivery and failure tracking;
- notification preferences.

Acceptance:
- object URLs are not permanently public;
- file download checks authorization at request time;
- notification retries do not duplicate business transactions;
- provider failure is visible and retryable;
- sensitive document access is audited.

---

# 8. Workflow specifications

## 8.1 Visitor workflow

```text
Visitor arrives
 -> guard searches active pass or creates walk-in request
 -> pass/host identity is verified
 -> resident approval required if policy says so
 -> guard validates QR/OTP and visitor status
 -> entry event recorded atomically
 -> resident notified
 -> visitor exits through an allowed gate
 -> exit event recorded
 -> pass completed
```

Exception cases:
- host does not respond;
- pass expired;
- visitor blacklisted;
- visitor QR reused;
- visitor changes vehicle;
- exit occurs at a different gate;
- emergency override;
- offline gate operation.

Emergency overrides require reason, operator, supervisor notification and immutable audit event.

## 8.2 Maintenance workflow

```text
Resident submits ticket
 -> category and priority validation
 -> SLA policy selected
 -> department queue
 -> supervisor triage
 -> technician assigned
 -> work started
 -> work logs, checklist and materials
 -> technician marks complete
 -> supervisor/resident verification
 -> close or reopen
 -> feedback and reporting
```

## 8.3 Club booking workflow

```text
Member selects facility and slot
 -> membership status checked
 -> facility policy checked
 -> availability/capacity locked transactionally
 -> price and guest rules calculated
 -> payment or approved credit checked
 -> booking confirmed
 -> QR/access pass generated
 -> facility check-in
 -> usage completed
 -> club accounting posted
```

## 8.4 Billing workflow

```text
Billing cycle opened
 -> eligible units selected
 -> effective-dated billing rules resolved
 -> charge lines calculated
 -> preview and exception report
 -> authorized approval
 -> invoice numbers allocated
 -> invoices published
 -> payment received
 -> payment allocated
 -> receipt issued
 -> journal posted
 -> overdue and collection report
```

## 8.5 Purchase workflow

```text
Requisition created
 -> budget and threshold validation
 -> approval chain
 -> RFQ / quotation collection
 -> comparative statement
 -> purchase order approval
 -> goods/service receipt
 -> vendor invoice matching
 -> payment approval
 -> accounting posting
```

## 8.6 State-machine rule

Every workflow must define:
- valid states;
- valid transitions;
- actor permission;
- preconditions;
- side effects;
- notification events;
- audit event;
- timeout/escalation;
- idempotency behaviour.

Do not implement workflows as arbitrary status string updates from the UI.

---

# 9. API specification

## 9.1 API standards

Base URL:

```text
/api/v1
```

Use:
- JSON request/response;
- UUID resource IDs;
- cursor pagination for high-volume event feeds;
- standard page pagination where suitable;
- consistent validation errors;
- request correlation ID;
- idempotency key for payments, bookings and external callbacks;
- optimistic concurrency (`version` or `ETag`) for editable records;
- OpenAPI 3.1 specification;
- UTC ISO-8601 timestamps.

Example success:

```json
{
  "data": {},
  "meta": {
    "request_id": "req_opaque_id"
  }
}
```

Example error:

```json
{
  "error": {
    "code": "FORBIDDEN",
    "message": "You do not have permission to perform this action.",
    "details": [],
    "request_id": "req_opaque_id"
  }
}
```

## 9.2 Endpoint catalogue

### Authentication and identity

```text
POST   /auth/login
POST   /auth/logout
POST   /auth/refresh
POST   /auth/password/forgot
POST   /auth/password/reset
POST   /auth/mfa/enrol
POST   /auth/mfa/verify
GET    /auth/sessions
DELETE /auth/sessions/{sessionId}
GET    /me
GET    /me/contexts
POST   /me/contexts/switch
```

### Platform and tenant

```text
GET    /platform/tenants
POST   /platform/tenants
GET    /platform/tenants/{tenantId}
PATCH  /platform/tenants/{tenantId}
POST   /platform/tenants/{tenantId}/suspend
POST   /platform/tenants/{tenantId}/activate
GET    /tenants/{tenantId}/societies
POST   /tenants/{tenantId}/societies
GET    /organizations
POST   /organizations
GET    /subscriptions
POST   /subscriptions
GET    /entitlements
```

### Society and property

```text
GET    /societies/{societyId}
PATCH  /societies/{societyId}
GET    /societies/{societyId}/buildings
POST   /societies/{societyId}/buildings
GET    /buildings/{buildingId}/units
POST   /buildings/{buildingId}/units
GET    /units/{unitId}
GET    /units/{unitId}/ownerships
POST   /units/{unitId}/ownerships
POST   /units/{unitId}/occupancies
POST   /units/{unitId}/move-requests
```

### Resident

```text
GET    /residents
POST   /residents/invitations
GET    /residents/{residentId}
PATCH  /residents/{residentId}
GET    /households/{householdId}
POST   /households/{householdId}/members
POST   /residents/{residentId}/verification
```

### Gate, visitor and delivery

```text
GET    /gates
POST   /gates
GET    /visitors
POST   /visitors
POST   /visitor-passes
GET    /visitor-passes/{passId}
POST   /visitor-passes/{passId}/approve
POST   /visitor-passes/{passId}/revoke
POST   /gate-events/validate-pass
POST   /gate-events/entry
POST   /gate-events/exit
POST   /gate-events/override
POST   /deliveries
POST   /deliveries/{deliveryId}/handover
GET    /security/incidents
POST   /security/incidents
POST   /security/offline-sync
```

### Maintenance

```text
GET    /maintenance/tickets
POST   /maintenance/tickets
GET    /maintenance/tickets/{ticketId}
POST   /maintenance/tickets/{ticketId}/assign
POST   /maintenance/tickets/{ticketId}/comment
POST   /maintenance/tickets/{ticketId}/start
POST   /maintenance/tickets/{ticketId}/complete
POST   /maintenance/tickets/{ticketId}/close
POST   /maintenance/tickets/{ticketId}/reopen
GET    /maintenance/assets
POST   /maintenance/assets
POST   /maintenance/assets/{assetId}/inspections
POST   /maintenance/work-orders
```

### Club

```text
GET    /clubs
POST   /clubs
GET    /clubs/{clubId}/memberships
POST   /clubs/{clubId}/memberships
POST   /memberships/{membershipId}/renew
POST   /memberships/{membershipId}/suspend
GET    /clubs/{clubId}/facilities
POST   /clubs/{clubId}/facilities
GET    /facilities/{facilityId}/availability
POST   /bookings
POST   /bookings/{bookingId}/cancel
POST   /bookings/{bookingId}/check-in
GET    /clubs/{clubId}/events
POST   /clubs/{clubId}/events
```

### Finance and accounting

```text
GET    /finance/books
GET    /finance/chart-of-accounts
POST   /finance/chart-of-accounts
GET    /billing/cycles
POST   /billing/cycles
POST   /billing/cycles/{cycleId}/preview
POST   /billing/cycles/{cycleId}/approve
POST   /billing/cycles/{cycleId}/publish
GET    /invoices
GET    /invoices/{invoiceId}
POST   /payments
POST   /payments/webhooks/{provider}
POST   /payments/{paymentId}/allocate
POST   /payments/{paymentId}/refund
POST   /accounting/journals
POST   /accounting/journals/{journalId}/post
POST   /accounting/journals/{journalId}/reverse
GET    /accounting/trial-balance
GET    /accounting/profit-and-loss
GET    /accounting/balance-sheet
GET    /accounting/bank-reconciliation
```

### Procurement, HR, documents, communications

```text
GET/POST /vendors
GET/POST /contracts
GET/POST /purchase-requisitions
POST     /purchase-requisitions/{id}/approve
GET/POST /purchase-orders
GET/POST /employees
GET/POST /attendance-events
GET/POST /leave-requests
GET/POST /documents
GET      /documents/{documentId}/download-url
GET/POST /announcements
GET      /notifications
PATCH    /notification-preferences
GET      /reports
POST     /reports/jobs
GET      /audit/events
```

All endpoints must be fully specified in OpenAPI with schemas, permission requirements, error cases, pagination and idempotency rules. The catalogue above is not permission to leave endpoints undocumented.

---

# 10. Frontend architecture and portals

## 10.1 Application workspaces

Use a single Next.js application initially, with role-aware workspace layouts.

```text
app/
├── (public)/
│   ├── login/
│   ├── register/
│   └── recover/
├── (platform)/
│   ├── platform-admin/
│   ├── reseller/
│   └── support/
├── (society)/
│   ├── admin/
│   ├── committee/
│   ├── finance/
│   ├── maintenance/
│   └── security/
├── (resident)/
│   ├── home/
│   ├── property/
│   ├── visitors/
│   ├── maintenance/
│   ├── bills/
│   └── community/
├── (club)/
│   ├── club-admin/
│   ├── members/
│   ├── facilities/
│   ├── bookings/
│   ├── events/
│   └── restaurant/
├── (vendor)/
│   └── portal/
└── (employee)/
    └── self-service/
```

Route groups are for layout and organization. They are not security boundaries.

## 10.2 Frontend feature structure

```text
features/
├── auth/
├── context-switcher/
├── platform/
├── society/
├── property/
├── residents/
├── visitors/
├── security/
├── maintenance/
├── assets/
├── club/
├── bookings/
├── finance/
├── accounting/
├── procurement/
├── hr/
├── documents/
├── notifications/
└── reports/
```

Each feature should own:
- page components;
- feature components;
- schemas;
- hooks;
- API service functions;
- types;
- tests.

## 10.3 Portal UX requirements

### Resident PWA

- bills and receipts;
- visitor invitation;
- visitor approval;
- maintenance requests;
- bookings;
- notices;
- household and vehicle information;
- profile and privacy settings.

### Security PWA

- large touch targets;
- minimal typing;
- camera and QR scan;
- active gate and shift clearly displayed;
- visitor queue;
- delivery queue;
- emergency actions;
- offline queue indicator;
- visible sync status.

### Maintenance PWA

- assigned work;
- task checklist;
- photos;
- parts used;
- work logs;
- completion submission;
- offline draft support.

### Admin portal

- configurable dashboards;
- approvals;
- searchable tables;
- bulk operations with confirmation;
- export permission checks;
- audit history;
- operational exceptions.

## 10.4 Design system

- responsive desktop, tablet and mobile layouts;
- accessible labels and keyboard navigation;
- consistent typography and spacing;
- semantic status colours;
- no colour-only status meaning;
- empty/loading/error states;
- confirmation for irreversible actions;
- timezone and currency shown clearly;
- tenant/society context always visible in admin workspaces.

---

# 11. PWA and future Expo strategy

## 11.1 PWA first

The PWA must support:

- installable manifest;
- secure service worker;
- push notifications where supported;
- camera and QR access;
- responsive layouts;
- controlled offline capability;
- cached non-sensitive shell assets;
- encrypted or minimized local data;
- retry and synchronization status.

Do not cache financial statements, identity documents or sensitive resident records indiscriminately.

## 11.2 Offline gate strategy

Offline gate operations are a security-sensitive feature.

- Register and authorize devices.
- Use short-lived signed offline policy bundles.
- Cache only the minimum active passes/allowlists needed.
- Do not cache unnecessary identity documents.
- Maintain monotonic event IDs or unique device event IDs.
- Store event time, device time and server receipt time.
- Mark events as offline-originated.
- Detect clock drift and replay.
- Synchronize idempotently.
- Flag conflicts for supervisor review.
- Never represent an offline event as a live server-verified approval.

## 11.3 Expo later

Keep API contracts, authentication semantics and domain models independent of the web client. When Expo is introduced, reuse:
- generated API client;
- shared TypeScript types;
- validation schemas where compatible;
- design tokens;
- permission definitions.

Do not attempt to share all UI components between Next.js and React Native.

---

# 12. Hardware and integration architecture

## 12.1 Adapter pattern

```text
Integration Orchestrator
├── Payment Gateway Adapter
├── SMS Adapter
├── WhatsApp Adapter
├── Email Adapter
├── QR Validation Adapter
├── RFID Adapter
├── Access Control Adapter
├── ANPR Adapter
├── Boom Barrier Adapter
├── CCTV/VMS Adapter
├── Attendance Adapter
└── IoT Adapter
```

Each adapter implements a documented interface and declares supported capabilities.

## 12.2 Hardware integration requirements

- device registration and unique credentials;
- mutual authentication where supported;
- encrypted communication;
- device health and heartbeat;
- retry and backoff;
- command timeout;
- idempotent command identifiers;
- event signature verification;
- command audit;
- manual fallback;
- device revocation;
- simulator for automated tests.

Do not allow a device to issue arbitrary database operations. Devices communicate through a restricted integration gateway.

## 12.3 Payment gateway requirements

- verify webhook signatures;
- idempotently process callbacks;
- reconcile gateway settlement;
- separate payment intent, capture, refund and settlement;
- handle pending and failed payments;
- never trust frontend payment success;
- preserve provider reference and raw callback securely;
- do not store card data.

---

# 13. Security, privacy and compliance

## 13.1 Authentication

- Argon2id password hashing with reviewed parameters;
- MFA for privileged roles;
- TOTP and recovery codes;
- short-lived access tokens;
- refresh token rotation and reuse detection;
- secure, HttpOnly, SameSite cookies for browser sessions;
- session revocation;
- device registration;
- login throttling;
- password reset protections;
- step-up authentication for high-risk actions.

## 13.2 Authorization

- server-side permission checks on every operation;
- tenant and society scope checks;
- resource ownership checks;
- explicit delegation and expiry;
- deny by default;
- no client-supplied tenant ID trusted without membership validation;
- object-level authorization to prevent IDOR;
- separate support access with reason and expiry.

## 13.3 Data protection

- TLS in transit;
- encryption at rest;
- field-level encryption for high-risk identifiers where appropriate;
- separate lookup hashes;
- KMS-managed keys in production;
- secrets manager;
- signed, short-lived document URLs;
- log redaction;
- minimal personal data;
- configurable retention;
- secure deletion workflow;
- backup encryption.

## 13.4 Audit

Record:
- actor;
- tenant and society context;
- action;
- resource;
- before/after metadata where appropriate;
- timestamp;
- request ID;
- source device/IP where appropriate;
- result;
- override reason.

Never put passwords, tokens, OTPs, full payment details or unredacted identity documents in audit logs.

## 13.5 India compliance

Provide configurable support for:
- Digital Personal Data Protection Act, 2023 and applicable rules;
- applicable cooperative society and apartment association requirements;
- GST/TDS where applicable;
- accounting and financial record retention;
- consent, notice and grievance processes;
- data access/correction/erasure workflows where legally applicable.

Legal applicability varies by entity and transaction. Do not hardcode a blanket rule. Obtain qualified legal and accounting review before production use.

---

# 14. Background jobs and event processing

Use a transactional outbox pattern for business events that trigger asynchronous work.

Examples:
- invoice published;
- payment captured;
- visitor pass approved;
- visitor entered;
- ticket assigned;
- SLA approaching;
- AMC expiring;
- membership expiring;
- booking confirmed;
- contract renewal due;
- notification delivery requested.

Worker requirements:
- idempotent handlers;
- bounded retries;
- exponential backoff;
- dead-letter queue;
- tenant-aware execution;
- job observability;
- manual replay controls;
- no duplicate financial postings.

Do not use Redis as the only record of a business event. PostgreSQL is the source of truth.

---

# 15. Reporting and analytics

## 15.1 Society reports

- occupancy;
- resident and unit directory;
- monthly maintenance collection;
- outstanding dues;
- expense summary;
- income and expenditure;
- balance sheet;
- trial balance;
- bank reconciliation;
- budget versus actual;
- vendor payments;
- committee and meeting records.

## 15.2 Security reports

- visitor entries and exits;
- gate-wise activity;
- pending approvals;
- delivery handovers;
- domestic help attendance;
- vehicle activity;
- incident reports;
- guard shifts and attendance;
- offline event reconciliation.

## 15.3 Maintenance reports

- open/closed tickets;
- SLA compliance;
- ageing;
- technician productivity;
- recurring defects;
- asset downtime;
- AMC and warranty expiry;
- preventive maintenance compliance;
- material consumption.

## 15.4 Club reports

- active and expired memberships;
- membership revenue;
- facility utilization;
- booking cancellation;
- no-shows;
- event attendance;
- restaurant revenue;
- club income and expenses;
- club trial balance and financial statements.

Exports must use the same permission model as on-screen reports.

---

# 16. Testing strategy

## 16.1 Test layers

1. Unit tests for domain rules.
2. Repository integration tests against real PostgreSQL.
3. API integration tests.
4. Contract tests for external adapters.
5. RBAC matrix tests.
6. Cross-tenant isolation tests.
7. Workflow/state-machine tests.
8. Financial invariants and reconciliation tests.
9. Concurrency tests for booking and visitor pass validation.
10. PWA and browser E2E tests.
11. Performance/load tests.
12. Backup restore and disaster recovery tests.

## 16.2 Mandatory security tests

- Tenant A cannot read Tenant B data.
- Society A cannot read Society B data under the same tenant unless explicitly authorized.
- A resident cannot read another unit's private documents.
- A guard cannot read finance records.
- A technician cannot access unassigned restricted work orders.
- A vendor cannot read another vendor's records.
- A club manager cannot access society accounting by default.
- A society treasurer cannot access club books by default.
- A revoked user session is rejected.
- Expired or replayed visitor passes are rejected.
- A user cannot approve an action outside their assigned scope.
- A document URL cannot be used after expiry.
- A support operator cannot access customer data without approved support context.

## 16.3 Financial tests

- debit equals credit;
- closed period rejects posting;
- duplicate webhook does not duplicate payment;
- duplicate payment does not duplicate journal;
- payment allocation cannot exceed available amount;
- refund creates correct reversal entries;
- society and club books remain isolated;
- report totals reconcile with ledger;
- rounding policy is deterministic.

## 16.4 Concurrency tests

- two users compete for the last booking capacity;
- two guards scan the same single-use visitor pass;
- two workers process the same webhook;
- two accountants attempt to post the same journal;
- billing cycle is triggered twice.

Expected result: exactly one valid business outcome where the operation is single-use.

---

# 17. Implementation milestones and phase gates

Do not use calendar estimates as the only completion metric. Use deliverables and acceptance gates.

| Phase | Scope | Exit gate |
|---|---|---|
| 0 | Discovery, architecture, ADRs, UX flows | Reviewed specification |
| 1 | Repository, CI, database, identity, tenancy, RBAC | Isolation and auth tests pass |
| 2 | Society, property, resident, committee | Lifecycle workflows pass |
| 3 | Resident portal and notifications | Resident E2E passes |
| 4 | Visitor, gate, delivery, domestic help | Gate workflow and replay tests pass |
| 5 | Maintenance, assets, preventive maintenance | SLA and work-order tests pass |
| 6 | Finance and double-entry accounting | Financial invariants pass |
| 7 | Club membership, facilities, bookings | Capacity and separate-books tests pass |
| 8 | Procurement, vendors and HR | Approval and access tests pass |
| 9 | Documents, communication and reports | Access and delivery tests pass |
| 10 | Hardware adapters and integrations | Simulator and failure tests pass |
| 11 | SaaS billing, reseller and dedicated provisioning | Deployment lifecycle tests pass |
| 12 | Enterprise hardening and launch | Production readiness signed off |

## 17.1 Phase 0 — Product and technical discovery

Deliverables:
- context diagrams;
- domain map;
- ERD;
- role/permission matrix;
- workflows;
- API conventions;
- ADRs;
- threat model;
- UI sitemap;
- deployment model.

Acceptance:
- every core domain has an owner and boundary;
- society and club accounting separation is documented;
- tenant hierarchy is unambiguous;
- critical workflows and exceptions are documented;
- no unresolved architectural blocker remains.

## 17.2 Phase 1 — Platform foundation

Implement:
- monorepo/repository conventions;
- CI pipeline;
- local Docker environment;
- migrations;
- identity;
- session management;
- tenant context;
- roles and permissions;
- audit;
- outbox and idempotency foundations.

Acceptance:
- login/logout/refresh works;
- MFA enrolment and verification works;
- context switching is validated server-side;
- cross-tenant tests pass;
- revoked sessions fail;
- migrations can build a clean database;
- CI blocks failed tests and lint.

## 17.3 Phase 2 — Society and property

Implement:
- organization;
- societies;
- buildings/floors/units;
- ownership history;
- occupancy;
- household members;
- committees;
- notices and meetings.

Acceptance:
- multiple societies per management company;
- multiple owners per unit;
- multiple historical occupancy records;
- former occupants lose active access;
- committee term history preserved.

## 17.4 Phase 3 — Resident portal

Implement:
- resident dashboard;
- profile;
- household;
- vehicles;
- notices;
- announcements;
- service request entry;
- visitor invitations.

Acceptance:
- resident only sees authorized properties;
- privacy controls work;
- notifications respect preferences;
- responsive PWA passes browser E2E.

## 17.5 Phase 4 — Security and gate

Implement:
- gates and shifts;
- visitor passes;
- QR/OTP;
- entry/exit;
- deliveries;
- domestic help;
- vehicle records;
- incidents;
- offline queue and sync.

Acceptance:
- replay and expiry rejected;
- event logs immutable;
- offline sync idempotent;
- guard permissions restricted by gate;
- supervisor override audited.

## 17.6 Phase 5 — Maintenance

Implement:
- ticket workflow;
- SLA;
- assignment;
- work orders;
- assets;
- preventive schedules;
- AMC/warranty;
- parts and inventory.

Acceptance:
- state transitions enforced;
- SLA escalation works;
- asset history retained;
- technician assignment scope enforced.

## 17.7 Phase 6 — Accounting

Implement:
- accounting books;
- chart of accounts;
- fiscal periods;
- billing;
- invoice;
- payments;
- allocations;
- journals;
- refunds;
- bank reconciliation;
- reports.

Acceptance:
- every posted journal balances;
- duplicate processing prevented;
- closed periods protected;
- society/club book isolation verified;
- ledger reports reconcile.

## 17.8 Phase 7 — Club

Implement:
- club entity;
- membership;
- facility;
- slots;
- capacity;
- booking;
- cancellation;
- refund;
- event;
- class;
- restaurant;
- club accounting integration.

Acceptance:
- club is independently configurable;
- multiple clubs per society supported;
- no overbooking under concurrency;
- club financial reports remain separate;
- member access expires/suspends correctly.

## 17.9 Phase 8 — Procurement and HR

Implement:
- vendor onboarding;
- contracts;
- requisitions;
- RFQ;
- purchase order;
- goods receipt;
- employee;
- shift;
- attendance;
- leave;
- payroll records.

Acceptance:
- approvals respect thresholds;
- vendor data isolation passes;
- employee access revocation works;
- contract reminders are delivered.

## 17.10 Phase 9 — Documents, communication and reporting

Implement:
- storage adapters;
- document versions;
- signed download;
- notifications;
- email/SMS/WhatsApp adapters;
- reports and exports.

Acceptance:
- unauthorized file access denied;
- provider failures retry safely;
- delivery state visible;
- exports are audited and permission checked.

## 17.11 Phase 10 — Hardware adapters

Implement simulators first, then selected real devices.

Acceptance:
- device credentials can be revoked;
- command/event audit exists;
- adapter failure does not corrupt core domain data;
- device retry does not duplicate actions;
- health status and alerting work.

## 17.12 Phase 11 — SaaS billing and deployment

Implement:
- plans;
- entitlements;
- usage metering;
- subscription lifecycle;
- reseller billing;
- dedicated provisioning;
- upgrade and migration process.

Acceptance:
- feature entitlements enforced server-side;
- suspension and grace rules work;
- dedicated instance uses the same release artifact;
- tenant usage and invoices reconcile.

## 17.13 Phase 12 — Production hardening

Implement:
- load tests;
- penetration testing;
- disaster recovery;
- restore drills;
- observability;
- alerting;
- runbooks;
- incident response;
- operational handover.

Acceptance:
- all release gates in Section 20 pass;
- critical/high security findings resolved;
- recovery objective demonstrated;
- rollback tested;
- operational ownership assigned.

---

# 18. Claude Code cloud development prompts

Run each prompt as a separate task. Keep this file in the repository and tell Claude Code to follow it.

## Prompt 0 — Repository audit and architecture baseline

```text
Read CLAUDE.md and docs/master-development-blueprint.md completely.
Inspect the existing repository and report the current structure, stack,
dependencies, code quality, tests, security gaps and reusable components.

Do not modify application code yet.

Create:
1. docs/architecture/system-context.md
2. docs/architecture/container-diagram.md
3. docs/architecture/domain-boundaries.md
4. docs/architecture/data-model-overview.md
5. docs/architecture/rbac-matrix.md
6. docs/architecture/threat-model.md
7. docs/decisions/ADR-0001-modular-monolith.md
8. docs/decisions/ADR-0002-tenant-isolation.md
9. docs/decisions/ADR-0003-accounting-boundary.md
10. docs/decisions/ADR-0004-deployment-model.md

Identify contradictions and unresolved decisions. Do not silently invent
business rules. Propose decisions and mark them for approval.
```

## Prompt 1 — Engineering foundation

```text
Implement Phase 1 engineering foundation according to the master blueprint.

Set up Go backend, Next.js frontend, PostgreSQL, Redis, Docker Compose,
configuration loading, structured logging, health endpoints, CI, linting,
formatting, migrations, OpenAPI generation and test infrastructure.

Use a reproducible local developer environment.
Create .env.example without secrets.
Add readiness and liveness endpoints.
Add database migration commands and seed commands.

Do not implement business modules beyond the foundation.
Run all tests and provide a file-by-file completion report.
```

## Prompt 2 — Identity, tenancy and RBAC

```text
Implement the identity, tenancy and authorization foundation.

Implement users, credentials, sessions, refresh token rotation, MFA,
tenant context, organization membership, society membership, role templates,
permission registry, scoped role assignments and authorization middleware.

Support a user with multiple roles and multiple society memberships.
Implement secure context switching.
Do not trust tenant or society IDs supplied by the browser.
Add object-level authorization.

Add exhaustive positive and negative RBAC tests and cross-tenant isolation tests.
Document every permission and route requirement.
Do not proceed until the security tests pass.
```

## Prompt 3 — Society and property

```text
Implement organization, society, building, floor, unit, ownership,
occupancy, household, resident, committee, meeting, resolution and notice
domains according to the blueprint.

Ownership and occupancy must be effective-dated and historical.
Support multiple owners and multiple occupants.
Do not overwrite historical ownership when ownership changes.
Implement approval workflows and audit events.

Deliver migrations, sqlc queries, Go services, APIs, Next.js pages,
forms, validation, permissions and E2E tests.
```

## Prompt 4 — Gate and security

```text
Implement the complete gate/security domain.

Include gates, guard profiles, shifts, visitor profiles, pre-approved passes,
walk-in registration, QR token hashing, OTP validation, host approval,
entry/exit events, cross-gate exit, deliveries, domestic help, vehicles,
incidents, emergency overrides and supervisor review.

Make pass validation atomic and replay resistant.
Do not expose private resident data to guards.
Implement a PWA security workspace with large touch controls.

Build an offline event queue with device registration, signed short-lived
offline policy, unique device event IDs, idempotent sync and conflict review.
Use a simulated device adapter first.
Add concurrency, replay, expired-pass and tenant-isolation tests.
```

## Prompt 5 — Maintenance and assets

```text
Implement maintenance tickets, categories, priorities, SLA policies,
departments, assignment, work orders, task checklists, work logs,
attachments, asset register, inspections, preventive maintenance,
AMC, warranty, spare parts and stock movements.

Implement explicit state machines and role checks.
Calculate SLA using society timezone and working calendars.
Add escalation jobs through the transactional outbox.
Build resident, supervisor and technician interfaces.
Test assignment restrictions, state transitions, SLA and asset history.
```

## Prompt 6 — Double-entry accounting and billing

```text
Implement finance and accounting as a controlled domain.

Create legal entities and separate accounting books for each society
and each independently managed club.
Implement chart of accounts, fiscal years, accounting periods,
journal headers, journal lines, posting, reversal, invoice, billing,
payments, allocations, refunds, expenses and bank reconciliation.

All money must use integer minor units and currency codes.
Every posted journal must balance.
Posted journals must be immutable.
Use transactional posting and idempotency.
Reject postings to closed periods.
Separate society and club accounting books.
Use clearing accounts for payment gateway settlement.

Add ledger, trial balance, profit and loss, balance sheet and
reconciliation reports. Test all financial invariants.
Do not implement accounting as simple balance updates.
```

## Prompt 7 — Club and booking

```text
Implement independently managed clubs, membership plans, memberships,
family memberships, renewals, suspension, facility resources,
operating hours, slots, booking policy, capacity, waitlists, guest rules,
QR check-in, cancellation, refund, events, classes and restaurant.

Use a separate accounting book per club.
A club manager must not automatically gain society accounting access.
Prevent overbooking using PostgreSQL transactions and locking or
appropriate exclusion constraints.
Add concurrency tests for last-slot and capacity races.
Implement member, receptionist and club-admin workspaces.
```

## Prompt 8 — Procurement and HR

```text
Implement vendor onboarding, verification, contracts, renewals,
purchase requisitions, RFQs, quotations, comparative statements,
purchase orders, goods receipts, vendor invoices and approval thresholds.

Implement employee profiles, departments, designations, shifts,
attendance, leave and payroll records/export.

Add separation-of-duties policies and vendor data isolation.
Do not claim statutory payroll compliance without jurisdiction-specific
requirements and review.
```

## Prompt 9 — Documents, notifications and reports

```text
Implement S3-compatible storage adapters, document metadata, versions,
permissions, retention, signed downloads and access audit.

Implement notification templates, user preferences, announcements,
in-app notifications, email, SMS, WhatsApp and push adapters.
Use provider interfaces and simulators.
Implement retry, dead-letter and delivery status.

Build permission-aware reports and export jobs.
Do not expose public permanent object URLs.
Test unauthorized downloads, retry behaviour and duplicate events.
```

## Prompt 10 — Hardware integration

```text
Implement adapter contracts and simulators for QR, RFID, access control,
ANPR, boom barriers, CCTV/VMS references, attendance and IoT.

Create device registration, credentials, health status, heartbeat,
command audit, event verification, retry, revocation and integration logs.

The core domain must not depend on a specific manufacturer.
Do not allow devices to access PostgreSQL directly.
Demonstrate failure handling and idempotent event processing.
```

## Prompt 11 — SaaS subscription and dedicated deployment

```text
Implement subscription plans, feature entitlements, usage metering,
trial, renewal, grace period, suspension, upgrade and reseller hierarchy.

Implement dedicated deployment provisioning using the same application
release artifact and migration lineage.

Add tenant-level feature enforcement in backend middleware/domain policy.
Add provisioning, upgrade, backup, restore and health runbooks.
Test plan expiry, grace periods, suspension and dedicated upgrade.
```

## Prompt 12 — Release hardening

```text
Perform an enterprise production readiness review.

Run:
- unit and integration suites;
- API contract tests;
- RBAC and cross-tenant tests;
- financial invariant tests;
- concurrency tests;
- browser E2E tests;
- load and soak tests;
- dependency and container scans;
- static analysis;
- secret scanning;
- backup restore tests;
- disaster recovery exercises.

Fix all critical and high findings.
Produce a release report with evidence, known risks, capacity results,
RPO/RTO results, rollback procedure, monitoring dashboards and
go/no-go recommendation.

Do not mark production ready based only on compilation or unit tests.
```

---

# 19. Git workflow and transfer from Claude Code Cloud to VS Code

## 19.1 Repository workflow

Use Git from the beginning.

Recommended branches:

```text
main
develop
feature/phase-01-foundation
feature/phase-02-property
feature/phase-03-resident
feature/phase-04-security
feature/phase-05-maintenance
feature/phase-06-accounting
feature/phase-07-club
release/*
hotfix/*
```

Rules:
- `main` contains production-ready releases.
- `develop` is the integration branch.
- Every phase uses a feature branch.
- Require pull request review.
- Require CI checks before merge.
- Tag releases.
- Never commit `.env`, private keys, production dumps or real resident data.

## 19.2 Claude Code Cloud to local development

1. Create the repository in GitHub.
2. Start Claude Code Cloud with the repository connected.
3. Add `CLAUDE.md` and this blueprint.
4. Run Prompt 0.
5. Review architecture decisions.
6. Run one phase prompt at a time.
7. Commit and push each completed phase.
8. Clone the same repository in VS Code.
9. Open it using Claude Code.
10. Run local Docker Compose and migrations.
11. Continue development on the same branches.
12. Keep cloud and local changes synchronized through Git.

Do not manually copy generated source folders between environments. Git is the source of truth.

## 19.3 Local developer commands

The project should provide consistent commands such as:

```bash
make setup
make dev
make test
make test-integration
make test-e2e
make lint
make format
make migrate-up
make migrate-down
make seed
make generate
make openapi
make build
```

Claude Code must implement these commands in the Makefile and document prerequisites.

---

# 20. Production readiness checklist

## 20.1 Functional

- [ ] All enabled modules have complete workflows.
- [ ] All role workspaces have permission-aware navigation.
- [ ] Multiple roles and multiple societies work.
- [ ] Society and club accounting are separate.
- [ ] Booking capacity is concurrency-safe.
- [ ] Visitor passes are replay resistant.
- [ ] Offline gate synchronization is tested.
- [ ] Notification failures are observable.
- [ ] Reports reconcile with source data.

## 20.2 Security

- [ ] MFA enabled for privileged users.
- [ ] Tenant isolation tests pass.
- [ ] Object-level authorization tests pass.
- [ ] No critical/high unresolved security findings.
- [ ] Secrets are managed outside source control.
- [ ] Sensitive fields are protected.
- [ ] Audit logs are tamper resistant.
- [ ] Document URLs expire.
- [ ] Rate limits are configured.
- [ ] Dependency and container scans pass.

## 20.3 Database and accounting

- [ ] Migrations tested from an empty database.
- [ ] Backup restore verified.
- [ ] Posted journals immutable.
- [ ] Journal balancing enforced.
- [ ] Duplicate payment processing prevented.
- [ ] Reconciliation reports validated.
- [ ] Accounting period closure tested.
- [ ] Society/club isolation tested.

## 20.4 Operations

- [ ] Health and readiness checks.
- [ ] Metrics and dashboards.
- [ ] Alerting and on-call ownership.
- [ ] Structured log redaction.
- [ ] Database monitoring.
- [ ] Redis monitoring.
- [ ] Object storage monitoring.
- [ ] Queue backlog alerts.
- [ ] Backup monitoring.
- [ ] Incident response runbook.
- [ ] Rollback runbook.
- [ ] Disaster recovery runbook.

## 20.5 Performance and resilience

Set and verify targets using realistic load tests. Initial engineering targets for planning, subject to hardware and workload validation:

- 99.9% monthly availability target for production SaaS;
- p95 API latency below 500 ms for ordinary read/write endpoints, excluding external providers and heavy reports;
- p99 below 1.5 seconds for ordinary endpoints under agreed load;
- no duplicate financial postings under retry;
- graceful degradation when SMS, WhatsApp or payment providers are unavailable;
- configurable RPO/RTO by deployment tier.

Do not promise these targets until load tests and infrastructure sizing support them.

---

# 21. Initial operational and deployment design

## 21.1 Local development services

```text
Next.js
Go API
Go worker
PostgreSQL
Redis
S3-compatible local object storage
Mail testing service
Mock payment provider
Mock hardware gateway
```

## 21.2 Production logical topology

```text
Internet
  |
WAF / Reverse Proxy
  |
Next.js Web Application
  |
Go API Cluster
  |------------------ Redis
  |------------------ PostgreSQL
  |------------------ Object Storage
  |------------------ Background Workers
  |------------------ Integration Gateway
  |
External Providers and Hardware
```

## 21.3 Backup

- PostgreSQL base backups plus WAL archiving/PITR.
- Object storage versioning and backup/replication strategy.
- Encrypted off-site copies.
- Separate backup credentials.
- Defined retention.
- Scheduled restoration tests.
- Dedicated deployment backup isolation.
- Documented RPO/RTO.

A backup that has never been restored is an assumption, not a recovery strategy.

---

# 22. Required deliverables from Claude Code

At completion, the repository must contain:

1. `CLAUDE.md`
2. `README.md`
3. Product requirements document
4. Architecture document
5. Domain model and ERD
6. PostgreSQL migrations for all implemented domains
7. Seed data and permission templates
8. OpenAPI specification
9. Go backend modules
10. Next.js portals
11. PWA implementation
12. Background workers
13. Adapter interfaces and simulators
14. Automated tests
15. Docker and deployment files
16. Monitoring configuration
17. Backup and restore scripts
18. Security and privacy documentation
19. User/admin manuals
20. Release and incident runbooks

## Final engineering instruction

Do not optimize for the number of screens or the amount of generated code.

Optimize for:
- correct domain boundaries;
- tenant isolation;
- reliable financial records;
- safe gate operations;
- predictable booking behaviour;
- explicit permissions;
- traceable approvals;
- maintainable modules;
- operational recoverability.

The platform is complete only when the workflows work end-to-end, the data is protected, and the operations can be supported in production.
