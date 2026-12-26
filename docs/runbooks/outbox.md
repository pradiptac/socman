# Messages do not arrive, or files stay closed

Business changes write an event to `integrations.outbox_events` in the same transaction. The worker queues each
event through Redis and handles it: it sends an email, puts a message into inboxes and queues it for each channel, or has a file checked for viruses. An event is retried with growing pauses, then
set aside as dead. Nothing is lost while Redis or the mail server is down.

1. Is the worker running, and does its `/readyz` answer 200?
2. Look at its metrics:
   - `outbox_unpublished_events` grows: the worker is down, or cannot reach Redis. It catches up by itself.
   - `outbox_dead_events` is above zero: continue with 3.
   Reminders, deadlines and planned work are events that wait for their time (ADR-0017). They are not counted here
   until it has come.
3. See why they failed:

   ```sql
   SELECT id, event_type, occurred_at, attempts, last_error
   FROM integrations.outbox_events WHERE dead_lettered_at IS NOT NULL ORDER BY occurred_at;
   ```

4. Correct the cause, such as an SMTP password, or a scanner that is down (`document.scan`), and queue each event again: `worker replay <id>`.

The office can do the same in the app, under Messages, Delivery: it shows what did not arrive in the last 30 days and offers to send it
again. Whoever publishes notices sees it on the notice too.

Someone says they got no email, but nothing failed? They may have turned that kind off. The message is in the app
either way.

Replaying is safe. An event that was handled is marked in the same transaction as its effects and does nothing
the second time. The one exception is an email accepted by the mail server just before a crash, which may arrive
twice; the newest link is the one to use.

If Redis lost its data, events that were queued but not handled stay behind:

```sql
SELECT id FROM integrations.outbox_events
WHERE published_at < now() - interval '1 day' AND processed_at IS NULL AND dead_lettered_at IS NULL;
```

Setting their `published_at` to null makes the worker queue them again.
