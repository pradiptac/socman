# ADR-0035: How we notice that something is wrong

**Status:** accepted for Phase 12 (owner approved)

- **Prometheus** collects numbers from the api, the worker, PostgreSQL, Redis, the machine and the website from outside. **Alertmanager** sends an email to two named people. **Grafana** shows one
  dashboard. All of it runs from `infrastructure/monitoring`, best on another machine.
- An alert means that somebody has to do something. `urgent` comes at once and again each hour, `soon` once a day. Each has a section in the [runbook](../runbooks/alerts.md).
- One message comes every day although nothing is wrong. If it stays away, the monitoring itself is broken.
- **Traces** (OpenTelemetry) go out only if `OTEL_EXPORTER_OTLP_ENDPOINT` is set. They name routes and queries, never values, people or customers.
- Metrics carry no names or IDs of customers either.
- The rules are tested with invented numbers (`rules_test.yml`), and `make test-monitoring` stops real parts and waits for the email.

**Consequences.** SMS and calls can be added in Alertmanager once a company is chosen. If the hosting company measures the database itself, turn off that part here and copy its alerts there.
