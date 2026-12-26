# ADR-0034: A second audit trail that nobody can change

**Status:** accepted for Phase 12 (owner approved)

Whoever has the login that owns the database can change audit rows. So a copy leaves the database each day.

- The worker writes each finished day (UTC) as one compressed file into a storage of its own, `AUDIT_S3_*`, with a different company or at least a different account.
- The storage locks each file until a date (S3 Object Lock, compliance mode). The worker checks that it did, and reports an error if not.
- Each file names the hash of the one before. A day that is missing or exchanged breaks the chain.
- `migrate audit-check` reads every file and compares it with the database, event by event, in both directions.
- The key of the worker may write and read there, and not shorten the lock.

**Consequences.** What happens between the last copy and a break-in can still be hidden, a day at most. The files contain what the audit trail contains: who did what, no passwords and no
contents of records. They are kept for `AUDIT_KEEP_DAYS` (365), and **cannot be deleted earlier, not even by us**: a lawyer has to confirm the period before the first real customer.
