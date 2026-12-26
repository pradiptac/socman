# ADR-0053: What a booking costs, on bills and as a deposit

**Status:** accepted for Phase 17.

- **A booking is income only of the society**, in an account that the office chooses. A club never appears here (ADR-0003).
- **It goes on the next bill after it has begun**, or after it was cancelled too late. Before that nothing is owed, so a cancelled booking needs no credit note.
  The bill names the place, the day and the time.
- **The view `amenity.charges` is all that `finance` reads.** Whether a booking is on a bill is known from the line of the bill, never from a mark on the booking, so
  the two cannot disagree. A draft that is discarded frees its bookings again.
- **Cancelling late** keeps the part that the place had when it was booked. The office can lower it to anything down to nothing, with a reason, until it is on a bill, also after the
  home has cancelled. Nobody who owns the home does that, since the bill is theirs.
  Afterwards the bill is lowered (ADR-0046).
- **The bill goes to the owner of the unit**, like all dues. When tenants book, the owners get a message.
- **The deposit is one of ADR-0047**, tied to the booking, and at most one for each. The society confirms a booking without waiting for it, and the screen says that it is missing.
  When the booking is over, cancelled or declined, the accountants are reminded to pay it back or keep a part, which needs two people.
- Each deposit is now recorded for its unit in the books, not only in its own list.

Known limits: no tax is added to a booking. If a bill with a booking is cancelled, the office bills it by hand. A unit that is not in use gets no bill, and so no line.
