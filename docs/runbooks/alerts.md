# What to do when an alert comes

`urgent`: look now, also at night. `soon`: today or tomorrow. The dashboard "CommunityOS" in Grafana shows what came before.
If it is more than a broken part, go on with [incident response](incident-response.md).

## The application

### WebsiteDown
Open the address yourself, once over the phone network. If the certificate or the name is wrong: the edge. If a page of ours shows an error: `web`. If nothing answers: the server or the hosting company.

### ApiDown
Logs of `api`. It names each setting that is wrong when it starts. If it starts and ends again: DatabaseDown, or the last release ([go back](rollback.md)). Guards carry on with prepared devices.

### WorkerDown
Logs of `worker`. Nothing is lost: it catches up by itself. Until then no emails, no reminders, no new files.

### TooManyErrors
In the log of the api, `level=ERROR` names the route and the cause. One route only: that function. All: the database or storage. Began with a release: [go back](rollback.md).

### SlowAnswers
The dashboard shows which route. Then: WaitingForDatabase, or one customer who runs many reports. The slowest queries:
`SELECT calls, mean_exec_time, query FROM pg_stat_statements ORDER BY total_exec_time DESC LIMIT 10`. What is normal stands in the [load test](../operations/load-test.md).

### CertificateEnds
The edge renews by itself 30 days before. Its log says why it could not: usually port 80 is closed, or the name leads elsewhere.

## Work in the background

### QueueStuck
Is the worker running, and Redis? Then [messages do not arrive](outbox.md).

### QueueUnknown
The worker runs but its numbers do not arrive: port 9090 must be open for Prometheus, and the address in `targets/application.yml` right.

### WorkGaveUp
[Messages do not arrive](outbox.md), from step 3. Correct the cause and queue the events again.

### RepeatedWorkStopped
The log of the worker, with the name in the alert. It tries again by itself; the alert ends when it worked once.

## Database, Redis, storage, scanner

### DatabaseDown
The status page of the provider, then its log. If it does not come back within 30 minutes, prepare [disaster recovery](disaster-recovery.md) while somebody goes on looking.

### DatabaseConnectionsLow
Each api and each worker uses up to 12. More copies than planned, or somebody with a tool of their own? `SELECT usename, application_name, state, count(*) FROM pg_stat_activity GROUP BY 1, 2, 3`.

### WaitingForDatabase
Many slow requests at once. As SlowAnswers. If it stays although no query is slow, add a copy of the api, or `pool_max_conns` in `DATABASE_URL`.

### RedisDown
Restart it. It holds no records: the worker fills it again from the database. Sign-in and all screens go on.

### RedisFull
Usually QueueStuck. Do not empty it by hand before the cause is known.

### StorageDown
Files do not open and cannot be added. Everything else works. The status page of the provider, then its key and address.

### ScannerDown
New files stay closed until it is back and are then checked by themselves. It needs 1.5 GB of memory and its update server.

## The machine

### DiskFull
Find what grows: logs, old images (`docker image prune`), backups on the wrong disk. **Never delete anything in the folder of the database.** If ArchivingFails too, the database keeps its log and fills the
disk: repair that first.

### DiskFillsUp
There is a week. Make the disk larger.

### MemoryLow
`docker stats`. The scanner needs 1.5 GB all the time. Otherwise a larger machine.

## Copies

### BackupLate
Run the backup by hand and read what it says. Until one worked, change nothing in the database.

### ArchivingFails
**From now on a disaster would lose work.** Is the target full or the key no longer valid? The log of the database names the command that failed. It catches up by itself. Then check that the newest file is
less than 5 minutes old.

### AuditCopyLate
The log of the worker, `audit copy`. The key, the address, or a storage that does not lock files. It catches up day by day.

### AuditCopyOff
`AUDIT_S3_*` are not set. Allowed for a trial, not with real customers.

## Security

### ManyFailedSignIns
Somebody tries passwords. After 5 failures each address and each account waits, so nothing has to be done at once. Look at the addresses in the log of the edge; if they are few, block them there. If a sign-in
worked among them: [incident response](incident-response.md).

### PasswordListSilent
New passwords are only checked against the short list that comes with the program. Allow the api to reach `api.pwnedpasswords.com`.

## The monitoring itself

### MonitoringWorks
Comes every day and needs nothing. **If it does not come, the monitoring is down:** `docker compose ps` in `infrastructure/monitoring`, and its email server.
