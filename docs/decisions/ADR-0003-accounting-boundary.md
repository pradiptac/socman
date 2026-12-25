# ADR-0003: Accounting boundary

**Status:** proposed; needs an accountant's review before Phase 6

- A society has its own accounting book, and so does every club. A journal belongs to one book.
- Journals post inside one transaction that checks balance, period and idempotency. Posted journals
  are immutable, enforced by trigger; corrections are reversals.
- When one payment covers both a society and a club, each book records its own share against a clearing
  account. Settlement between them is an explicit record.
- Society scope does not reach club resources (see `rbac-matrix.md`), so a treasurer cannot open club
  books by default.

**Open:** whether an unregistered club needs its own legal entity (review Q4), and whether dues attach
to the unit or the person (Q3).
