# ADR-0018: The books

**Status:** accepted for Phase 6

Double entry. Every report is worked out from the posted entries when someone looks. No balance is stored, so none can
disagree with the entries.

## What the database guarantees

The service checks the same things first, to give a good message. The database is what makes them true.

| Rule | How |
|---|---|
| An entry balances and has at least two lines | Trigger when a draft becomes posted |
| A line is a debit or a credit, never both or neither | Check |
| A posted entry never changes | Triggers on the entry and its lines; no right to truncate |
| Nothing is posted into a closed month | The same trigger, holding a lock that closing the month waits for |
| One bill, payment, expense or correction is posted once | Unique source |
| An entry is reversed once | Unique `reverses_id` |
| Nothing refers to another book, society or tenant | Composite foreign keys that include tenant and book |

Numbers of entries, bills, receipts, expenses and corrections run without gaps in each book, because a number is taken
in the transaction that uses it. Changes to one book therefore happen one after another, under a lock on the book.

## Decisions

- **An entry starts as a draft and becomes final by posting.** Entries written by hand may stay drafts. Up to a limit that
  the society sets, their author may post them; above it, someone else has to. The limit starts at zero.
- **Months close in order**, only when they are over and hold no drafts. The treasurer can open the last closed one again,
  with a reason that stays in the audit trail.
- **No closing entry at the end of a year.** The balance sheet works out the surplus from income and expenses.
- **The accounts for dues and for money paid ahead belong to the application.** Nobody posts on them by hand, so they always
  equal the sum of the open bills and of the unused payments. A test does many things in random order and compares them.
- **Comparing with the bank:** someone enters the balance of the statement and ticks the entries that are on it. It can be
  finished only when they explain the balance. Entries that are not on it stay visible for the next one.
- **Clearing accounts** are a kind of money account, for what a payment provider has taken in and not yet paid out. The books
  can hold them already; the first provider will use them.
- **Exports** neutralise text that a spreadsheet would run as a formula.

## Consequences

- Changes to one book wait for each other. A society sends its bills once a month and records payments by hand, so nobody
  will notice. If online payments change that, numbering is the only part to rethink.
- Reports read every entry of their time. An index on book and date serves that for years; stored month totals can be
  added later without changing a rule.
