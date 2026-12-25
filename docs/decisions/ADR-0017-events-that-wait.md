# ADR-0017: Events that wait for their time

**Status:** accepted for Phase 5

Deadlines, reminders, planned work and automatic closing all happen at a time, not because someone presses a button. They
use the outbox (ADR-0006): the change that makes a reminder necessary writes the event in its own transaction, with the
time before which it must not be published (`available_at`).

- **Nothing scans tables for what is due**, and no second scheduler can forget or repeat what the database already knows.
- **An event is a question, not an order.** When its time comes, the handler locks the record and looks whether it still
  applies: the request may be answered, the deadline moved, the plan paused. Then it does nothing. So nothing has to
  be cancelled when things change.
- After a stop of the worker, everything that became due meanwhile is handled once.
- Events that wait are not counted as a backlog.

| Event | When | What happens |
|---|---|---|
| `maintenance.deadline` | At 75 % of the time, and at the end of it | Reminder, then a message to the team and the manager |
| `maintenance.autoclose` | 3 days after the work is done | Closes it, unless someone answered |
| `maintenance.plan_due` | 6:00 on the day, where the society is | Creates the work and schedules the next |
| `maintenance.contract_ending` | 6:00, 30 days before the last day | Message to those who manage contracts |
| `approval.waiting` | 2 and 5 days after someone asked | Reminder to those who decide, then to the society administrators |

**Approvals are never decided by time.** Nobody's silence should give a home to a new owner or pass a resolution.
