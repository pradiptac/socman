# ADR-0065: Bill numbers, charges for some homes, and payments from a file

**Status:** accepted. Extends [ADR-0019](ADR-0019-bills-and-payments.md) and [ADR-0043](ADR-0043-bringing-in-lists.md).

- **A bill keeps the prefix that it was sent with.** The counter stays one per book, with no gaps and no new start each year.
  The prefix is only written before it, and a change counts from the next bill on. Whether the law asks for another form is a
  question for the tax adviser.
- **The prefix ends with a letter, `/` or `-`.** Otherwise `LV2` with bill 15 would look like bill 215.
- **A charge can be for some buildings, or for homes used in some way** (let, lived in by the owner, empty). What counts is the
  date of the bill. The owner still gets it: the unit owes, not the tenant. Conditions add up, and do not go with amounts per unit.
- **Payments from a file go through the checks of a typed one**, and all of them are saved or none. They are posted at once,
  because a typed payment is too. A file holds up to 1,000, as each one is settled against bills while the book is locked.
- **A payment that seems to be there already is a mistake of its row**: the same unit, way and number, or the same unit, day,
  amount and way when there is no number. Two equal payments in cash on one day are typed by hand.
