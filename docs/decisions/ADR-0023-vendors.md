# ADR-0023: Vendors

**Status:** accepted for Phase 8

## One vendor for each book

A vendor belongs to the book that pays, that of the society or of a club, and so do its orders, contracts and bills. A company that works for
two societies has two records. They share nothing, and neither society learns of the other.

## Their login

- A vendor gets in by invitation. The role follows from being a current contact of an approved or waiting vendor, and is never assigned. Removing the
  person, or blocking the vendor, ends it at once.
- The vendor has endpoints of its own under `/vendor-portal`. They leave out what is internal: ratings, reasons, other prices, names of staff.
- Someone can work for several vendors, also of different customers. They switch between them like between societies.

## Where a vendor is paid

Changed bank details are the usual way to steal from an organisation. So:

1. Whoever enters them adds a proof, such as a cancelled cheque.
2. Someone else opens the proof and **types the number again**. A different number is refused.
3. Until then the vendor is not paid at all, neither to the old account nor to the new one.
4. The number is stored encrypted. Every screen and record shows its last four characters.

A payment by transfer needs approved details, and the bill keeps which ones were used. CommunityOS records payments. It does not send any.

## From delivery to payment

- What arrives is counted for each line. Things for the store go into the stock of spare parts in the same transaction.
- A bill needs its file before it can be approved. Its approval posts it: the expense account against what vendors are owed (2250).
- Payments and their undoing are entries too. Someone other than who recorded a payment has to undo it.
- An order has one expense account. Taxes on a bill are part of its amount and not split off, until an accountant says how.

## Reminders

They are events that wait (ADR-0017): the end of a contract, a document that expires, a delivery that is late, a bill that falls due. Each
looks at the record again before it writes, so a renewed contract stays quiet.
