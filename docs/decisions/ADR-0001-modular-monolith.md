# ADR-0001: Modular monolith

**Status:** accepted (set by the blueprint)

One Go module produces three commands: `api`, `worker` and `migrate`. Domains are packages under
`backend/internal`, each owning its tables.

**Why.** Bookings, billing and postings need one transaction across domains. Services would replace
that with distributed consistency before there is a load that needs it.

**Consequences.** Boundaries are held by review and package structure, not by a network. Splitting out
a service later needs a new ADR. Worker and adapter code stays inside the Go module, not at the
repository root as §4.4 shows, because Go's `internal` rule would block the imports.
