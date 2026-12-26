# ADR-0049: Meters, automatic bills and the charge for moving

**Status:** accepted.

- **Readings are whole thousandths**, never decimals of the computer. A charge has one price; there are no steps yet.
- **A bill charges what was used between its last reading and the newest one**, each reading once. A unit without a new reading has no such line.
  The first reading, and one after a meter was replaced, only marks a start.
- A reading that is lower than the last is refused unless somebody says that the meter was changed. Only the newest one that
  no bill used can be removed.
- **On the day that the society chooses, the bills are prepared, never sent.** The office looks at them, and a second person
  approves. The preparer of record is the person who turned it on, and the office sends them for approval: whoever does that cannot approve them. If no charge applies, the office hears that nothing was prepared.
- **Moving in or out** prepares a bill if the society entered an amount. Moves that come in by a list, or are older than 60 days, cost nothing.
  Unpaid dues are shown to whoever decides about a move and never block it.

Known limits: a lease that just ends makes no charge, and use on a bill that was cancelled later is billed by hand.
