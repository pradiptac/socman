# ADR-0003: Accounting boundary

**Status:** accepted for Phases 6 and 7. The points under "To confirm" need an accountant before real money is recorded

- A society has its own accounting book, and so does every club. A journal belongs to one book.
- Only the package `accounting` writes journals. Others ask it to post, in their own transaction.
- Journals post inside one transaction that checks balance, period and idempotency. Posted journals
  are immutable, enforced by trigger; corrections are reversals.
- When one payment covers both a society and a club, each book records its own share against a clearing
  account. Settlement between them is an explicit record.
- Society scope does not reach club resources (see `rbac-matrix.md`), so a treasurer cannot open club
  books by default.
- Dues are owed by the unit, and each bill names who owned it then (review Q3).
- A club always gets its own book. It gets a legal entity of its own only if it is registered (review Q4).

ADR-0018 says how the books work, ADR-0019 how bills and payments use them, and ADR-0020 how clubs do.

## To confirm with an accountant

1. That the club of a society may keep a separate book under the legal entity of the society.
2. The chart of accounts that a new book starts with, of a society and of a club (`chart` in `internal/accounting/books.go`).
3. That income counts on the date of the bill, not when the money arrives, also for a club membership that
   lasts a year.
4. Whether and how GST and late fees apply. The application contains no rate and charges neither until someone enters
   it and says who confirmed it.

All questions in one letter, ready to send: [accountant.md](../for-experts/accountant.md).
