# ADR-0047: Deposits

**Status:** accepted.

- **A deposit is owed, not earned.** It is posted to a liability account of its own and never pays a bill by itself.
- **It leaves in two ways:** paid back, or kept as an income that somebody names. Both need a reason and a second person,
  whatever the amount.
- The database refuses to pay back and keep more than was taken.
- The owners of the unit see it with their bills. A deposit entered by mistake is undone with a reversal, like a payment.
- The society's own fixed deposits at a bank are not part of this. They are accounts under Bank and cash.
