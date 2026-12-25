# ADR-0002: Tenant isolation

**Status:** accepted for Phase 1; reviewed and kept in Phase 2

Shared tables with a tenant column, protected by three independent layers:

1. **Context.** The active tenant and society are stored on the server-side session. Switching is
   validated against memberships. The browser never supplies a trusted tenant ID.
2. **Authorization.** Services check the loaded object, not only the route.
3. **Row-level security.** The API logs in as a role that does not own the tables. Each transaction
   sets its tenant; with none set, tenant tables return nothing.

Composite foreign keys also stop a row from pointing across tenants.

**System transactions.** Authentication, platform administration and the worker must cross tenants.
They use `SystemTx`, and a test fails if any package outside a short allow-list calls it.

Phase 2 added two uses inside packages already on that list. Inviting a resident touches logins, which belong to no
tenant, so `authorization.RegisterLogin` runs that transaction. Management links join two tenants (ADR-0011).

**Why now.** §5.4 says to add row-level security only once context propagation is designed and tested.
Phase 1 does both, and adding policies to empty tables is far cheaper than to populated ones.

**Limits.** Row-level security here catches a forgotten filter. It does not contain an attacker who can
already run arbitrary SQL as the API's role.
