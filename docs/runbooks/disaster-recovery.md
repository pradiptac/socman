# The database or the server is gone

For the shared installation. The one of a single customer: [its own runbook](dedicated-installation.md#restore). Why: [ADR-0036](../decisions/ADR-0036-disaster-recovery.md).

**Aim: running again within 4 hours, with at most 15 minutes of work lost.**

## Decide

| What happened | Do |
|---|---|
| The program is broken, the data is right | [Take the release back](rollback.md) |
| A person deleted or changed something by mistake | Correct it in the app. Nearly nothing is really deleted |
| Much data is wrong, and cannot be corrected one by one | Back to a time before it. **Everybody loses what came after** |
| The database or the region is gone | Back to the last moment |

One person decides and writes down when. For going back in time, ask the owner: customers lose work.

## Put it back

1. **Stop `api` and `worker`**, so that nobody writes into the old one. Guards carry on with prepared devices.
2. Make a **new** database from the backups. Never write over the old one: it may still be needed.
   - *Managed:* "restore to a point in time", into a new instance, in the same private network.
   - *Our own server:* unpack the last full copy, set `restore_command` and, for an earlier time, `recovery_target_time` and `recovery_target_action = promote`, and make an empty file
     `recovery.signal`. The lines are in `infrastructure/recovery/drill.sh`.
3. If the logins are missing, make them as in [deployment](../operations/deployment.md#database-logins).
4. Put the new address into `DATABASE_URL` and `MIGRATION_DATABASE_URL`.
5. **`migrate up`**, then **`migrate check`**. It looks whether both sides of every entry agree, whether bills, payments and stock add up, whether numbers are missing, and whether every file is there.
6. If files are missing, bring them back from the older versions in the storage, or from its copy, and check again.
7. Start `api` and `worker`, sign in, and look at one society that you know.
8. Emails and messages that waited at that moment go out once.
9. Make a full copy at once, and make sure that the new database sends its log away.

## Tell people

From when the records are, and what to enter again: visitors, payments and expenses since then. Guards see at their gate who is inside; those who came in the time between are missing.

## Redis or the files

- **Redis** holds no records. Start an empty one. Within 15 minutes the worker queues again what was lost.
- **Files:** switch to the copy (`S3_ENDPOINT`, `S3_PUBLIC_ENDPOINT`, keys), then `migrate check`.

## Practise

| When | What | Who |
|---|---|---|
| When a phase is finished, and for every pull request | `make test-recovery` in CI: lose a database, put it back twice | Nobody |
| Before the first customer | The steps above with the real provider, with a clock | Both people who get the alerts |
| Every three months | The same, by somebody who did not do it last time | |

Write down: date, who, how long until it ran, how much was lost, what was unclear.

| Date | Where | Back after | Lost | Notes |
|---|---|---|---|---|
| | | | | |
