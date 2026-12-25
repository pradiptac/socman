# ADR-0019: Bills and payments

**Status:** accepted for Phase 6

## Bills

- **The unit owes, the bill names a person.** The name is kept as it was then. After a sale the new owner sees what is still
  unpaid and everything from the day they bought; the former owner sees nothing more.
- **Bills are prepared together, checked, and approved by someone else.** Only then do they get numbers, count in the books
  and reach the owners. Preparing lists what was missing, such as a unit without an area.
- Each charge is the same for every unit, by area, or an amount for each unit. **Each line is rounded to the smallest coin,
  half upwards; the total is their sum** and is not rounded again.
- **A charge that was billed is not edited.** A change ends it and starts a new one from a month on, so old bills still explain
  themselves.
- **Taxes and late fees are off.** Someone has to enter the rate and who confirmed it. A late fee is a line on the next
  monthly bill, and never counts on an earlier late fee.

## Payments

- The office records what arrived. **A payment settles the oldest bill first,** unless it names another. What is left counts as
  paid ahead and is used by the next bill.
- **Two steps in the books:** the whole payment is first credit of the unit, and what it pays of a bill then moves over in an
  entry of its own. Any step can be undone by its mirror image, whatever happened since.
- **There is no separate call to allocate,** although the blueprint lists one. A payment is allocated when it is recorded, and
  credit when the next bill is sent. A second way would allow states that the first never makes, such as credit next to an
  overdue bill.
- The sums on bills and payments are kept by a trigger on the allocations, and checks refuse to use more than there is.
- **The same payment is not recorded twice:** the request carries an idempotency key, and the number of a transfer or cheque
  counts once for each account and unit.

## Corrections

- A sent bill, a payment, an expense or an entry is never changed. Someone asks to undo it or to pay money back, gives the
  reason, and **someone else approves**. The approval posts the opposite entry, in one transaction.
- Undoing a payment opens the bills that it paid. Cancelling a bill sets free what was paid on it.
- Money can go back only as far as no bill has used it. While someone asks for it back, no bill uses it.

## Not yet

Online payment waits for the choice of a provider. It will record payments through the same service, against a clearing
account, once per event of the provider.
