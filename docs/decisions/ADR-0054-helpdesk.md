# ADR-0054: Requests find their person, and lateness is heard further up

**Status:** accepted for Phase 17. The owner approved the levels and automatic assignment on 2026-12-26. It adds to ADR-0016.

- **The kind of request names the team, and within it the person with the least open work gets it.** Among equals it is the one who got something longest ago.
  Whoever is on leave for the whole day, or gives out work themselves, is left out. If nobody is there, it waits for the supervisor as before.
- **Automatic assignment is not a reply.** Otherwise the first deadline would always be met. A person who answers, starts the work or gives it out counts.
- The society can turn it off. A supervisor can always give the work to somebody else.
- **Four levels:** the person who has it, shortly before the deadline; the team, when it has passed; the maintenance manager, some time later; and the committee, later still.
  The society sets the times for each priority. The first values are:

| Priority | Manager | Committee |
|---|---|---|
| Emergency | 1 hour late | 4 hours late |
| Urgent | 4 hours late | 2 days late |
| Normal and low | 1 day late | 3 days late |

- **The committee hears only of work that is not solved**, not of a missing reply, and not about each request twice. It is everyone with `maintenance.ticket.oversee`.
- **Reports** count requests by team, kind and building: open, late, solved, time and rating.

Known limits: the least open work counts requests, not hours. Skills and shifts are not considered.
