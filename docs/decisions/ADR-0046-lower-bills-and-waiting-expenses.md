# ADR-0046: Lowering a bill, and expenses that wait

**Status:** accepted. Extends [ADR-0019](ADR-0019-bills-and-payments.md).

- **A bill is never changed.** A discount or credit note takes something off its lines with an entry of its own and a reason
  that the owner reads. What was paid too much stays with the unit and counts for its next bills.
- **One limit for all.** It is the one that the society already has for entries by hand. Up to it, what is taken off one bill
  *in total* counts at once, so that nobody splits a large discount into small ones. Above it a second person approves.
- **An expense above the limit waits.** It has no entry in the books until a second person approves it. Before Phase 15 the
  others were only told. The money may have left the bank already; then the comparison with the bank shows the difference.
- **A lowered bill cannot be cancelled**, only lowered to nothing. Undoing both would take the same amount out twice.
- **Tax on the line is not lowered by itself.** Whether it may be is a question for the tax adviser.
