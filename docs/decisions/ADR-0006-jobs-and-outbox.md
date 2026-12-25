# ADR-0006: Outbox and jobs

**Status:** accepted

Business code writes an event to `integrations.outbox_events` in its own transaction. The worker relays
it to Redis (asynq) and runs the handler.

- PostgreSQL stays the record. The Redis message holds only the event ID.
- Delivery is at least once. The handler locks the event row, does its work and sets `processed_at` in
  one transaction, so a repeat changes nothing. An email can still be sent twice if the worker dies
  between sending and committing.
- Failures back off exponentially. After the last retry the event is marked dead-lettered in PostgreSQL,
  and `worker replay <event-id>` sends it again.
- Payloads must not contain secrets. Password links are created when the email is sent.
