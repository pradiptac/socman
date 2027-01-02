# ADR-0076: Fixed deposits, advances for one purpose, and bills from a file

**Status:** accepted. Extends [ADR-0003](ADR-0003-accounting-boundary.md) and [ADR-0066](ADR-0066-late-fee-taken-back.md).

**Fixed deposits**

- **The expected interest is a note.** It reaches the books when the bank has paid it. Whether a society has to book it earlier is a question for its accountant.
- Placing, interest and the end are entries like those by hand, with the same limit for a second person. They are corrected on the page of the deposit, so that page and books agree.
- Reminders come 30 and 7 days before the end.
- Entries by hand can use this account, because a deposit may have been in the books before. So the end is refused when the account no longer holds the amount.
- Tax that the bank keeps back is an entry by hand. A deposit that is renewed is ended and entered again.

**Advances for one purpose**

- **A payment can be kept for one income,** such as maintenance. It then pays only the lines of bills for that, and the tax on them, and waits if there are none. Everything else works as before.
- Payments for a purpose are used first for their lines; other money then pays what is left.
- When something is taken off a bill, other money becomes free first, and money for a purpose only for what its own lines no longer need.
- A payment for one purpose that is entered late takes back a late fee only if nothing else was overdue.
- **The office can free it for all bills.** The owner gets a message. Turning a free payment into one with a purpose is not possible: it may have paid something already.
- Payments from Excel and payments that owners report have no purpose.

**Bills from a file**

- **They become the bills of that month,** numbered and sent like all others, after a second person has approved them. A month has either these or prepared ones, never both.
- Each row is one line: a unit, a charge or income, and an amount. Lines for tax are amounts only and are not in the tax report.
- A file can have 30,000 rows. A bill has at most one late fee.
- To correct one, discard them all and bring in the corrected file.
- Bookings of shared places and readings of meters are not added. They wait for the next bills that the app prepares.
