# ADR-0073: Who came to a shared place, and homes that pause

**Status:** accepted. Extends [ADR-0052](ADR-0052-shared-places.md) and [ADR-0069](ADR-0069-limits-and-waiting-for-places.md).

- **Marking who came is a choice for each place.** The guard sees the bookings of today: home, place, time and number of people, and nothing about money or the reason. The
  office can mark and correct for a week.
- **No mark is no fault.** Only “did not come” counts, never a booking that everybody forgot to mark.
- **A pause, not a charge.** A charge is money for no service, and a society would need a decision for it. After some late cancellings or missed bookings, a home cannot
  book for some days. Each society turns this on and sets the numbers; 3 times in 60 days and 14 days are only what the form suggests.
- **A booking that the office cancels later** no longer says that nobody came, and a pause that rested on it ends.
- **Nothing counts from before the rule was turned on,** also when the office marks it later, and what led to a pause is not counted again.
- **A home is warned first:** the dialog to cancel says that it counts, and how often it has happened. The office can end a pause with a reason, and can book for the home meanwhile.
- **Bookings that are there stay.**
- Guards get a permission of their own for it, `amenity.booking.check_in`, so that they see no other bookings.
