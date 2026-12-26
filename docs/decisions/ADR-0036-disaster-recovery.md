# ADR-0036: What a disaster may cost

**Status:** accepted for Phase 12 (owner approved)

| | Work that may be lost | Time until it runs again |
|---|---|---|
| Shared installation | 15 minutes | 4 hours |
| Installation of one customer | 1 day | 1 working day |

- **Shared:** a full copy each night, and the log of all changes sent away every 5 minutes. From both the database can be put back to any second. A managed database calls this point-in-time
  recovery. `infrastructure/recovery/postgresql.conf` holds the same settings for a server of our own.
- **Files** live in a storage that keeps older versions, copied to a second place.
- **One customer:** a nightly encrypted backup (ADR-0032).
- `infrastructure/recovery/drill.sh` destroys a database in CI, which runs when a phase is finished and for every pull request, and puts it back twice, to the last moment and to just before a mistake.
- `migrate check` tells whether records and files are complete and agree. It runs after every restore.
- **A release goes back without the database going back.** Migrations only add, so the previous release works on the new schema. `rollback.sh` proves it with the browser tests of the previous release.

**Consequences.** The log of 5 minutes leaves room for noticing that it stopped (`ArchivingFails`). Four hours are only realistic if the drill has been done with the real provider, by the people who
would do it, before the first customer.
