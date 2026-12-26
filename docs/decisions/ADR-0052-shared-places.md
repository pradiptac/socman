# ADR-0052: Shared places without a club

**Status:** accepted for Phase 17. The owner approved who books, approval, prices, cancelling and repeated bookings on 2026-12-26.

- **Its own module and schema, `amenity`.** A club has members, guests, a waiting list and books of its own. A hall of the society has none of these, so
  sharing the tables of the club would mean exceptions in all of them.
- **A home books, not a person.** Limits, price and deposit belong to the unit. Who lives there today sees the booking; whoever moves in later does not. Whoever booked keeps seeing it as long as they are at home there.
- **The database refuses two bookings for the same time** with an exclusion constraint that includes the time to clean. A place for several bookings at once,
  such as three equal courts, has numbered spots, and each is protected on its own.
- **A request holds the time** until the office decides. If nobody has decided when it begins, it is declined by itself.
- **Everyone sees that a time is taken, and only the office sees by whom.**
- **The price is worked out on the server.** The app sends what the person was shown, and a difference is refused, so nobody books at a price they did not see.
  Price, deposit and rules for cancelling are kept with the booking. Later changes count for new bookings.
- **Every week, up to 92 days from today**, or further if the place allows it for a single booking. If some days are taken, the person hears which, and chooses whether to book the others.
- **Late bills:** a society can pause bookings for homes with a bill that is late. It is off at first. A tenant reads only that bookings are paused, not what the owner owes.
- The office can book for any home, also beyond the limits, but nobody decides about a request of their own home.
- Closing a place for some time shows how many bookings that ends, and asks again. These homes pay nothing.
  A booking that has already begun stays, because it was used and may be on a bill. The office settles that with the home.

Known limits: each week of a series that needs approval is confirmed on its own. There is no waiting list, no check-in, and no limit that several places share. Bookings stay when a household moves out, until the office cancels them.
