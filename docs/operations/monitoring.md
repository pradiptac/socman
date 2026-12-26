# Monitoring

Why it is built like this: [ADR-0035](../decisions/ADR-0035-monitoring.md). What to do about each alert: [alerts](../runbooks/alerts.md).

## Set up

On another machine than the application if possible. It needs 1 GB of memory and a private way to the application.

1. A login that sees numbers and no data: `CREATE ROLE communityos_monitor LOGIN PASSWORD '…' IN ROLE pg_monitor;`
2. In `infrastructure/monitoring`: copy `env.example` to `.env` and fill it in. **Two different people** in `ALERT_FIRST` and `ALERT_SECOND`.
3. `targets/application.yml`: every copy of the api and the worker, with port 9090. `targets/website.yml`: the address that people use.
4. `docker compose up -d`. Prometheus and Grafana listen on this machine only; reach them through a tunnel.
5. Stop the worker for five minutes. Both people must get an email. Start it again.

`make test-monitoring` does all of this on your machine.

## What there is

| Number | Tells |
|---|---|
| `http_request_duration_seconds` | Requests by route and answer, and how long they took |
| `outbox_*` | How much work waits in the background, since when, and what gave up |
| `repeated_work_last_success_timestamp_seconds` | When each regular task was last done |
| `dependency_up` | Whether storage, scanner and email answer |
| `db_pool_*` | Connections to the database, and how long requests wait for one |
| `audit_copied_until_timestamp_seconds` | Until when the audit trail has a copy elsewhere |
| `failed_sign_ins_recent`, `password_leak_checks_total` | Attacks on passwords, and the list of stolen ones |
| `communityos_backup_last_success_timestamp_seconds` | Written by `backup.sh` of a separate installation |

None names a customer or a person. The log does, by ID, so it stays private. Keep logs 90 days and then delete them.

## A managed database

Take `postgres-exporter` out if the provider does not allow the login. Then set these alerts at the provider, to the same two people: does not answer, less than 10 % of the disk free, more than 80 % of
the connections used, and **point-in-time recovery is off or late**.

## Traces

Set `OTEL_EXPORTER_OTLP_ENDPOINT` for `api` and `worker` to any receiver of OpenTelemetry, for example Tempo or Jaeger in the same private network. `OTEL_TRACES_SAMPLER=parentbased_traceidratio` and
`OTEL_TRACES_SAMPLER_ARG=0.05` keep one of twenty. Without the address nothing is sent.

## The target of 99.9 %

That is 43 minutes in a month. The dashboard shows how much of the last 30 days the website opened. **Do not promise it in a contract** before three months with real customers support it.
