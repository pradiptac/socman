# ADR-0021: Sessions and places

**Status:** accepted for Phase 7

## One place where capacity is taken

- **A session is a time with places:** an hour on a court, an evening at a table, one lesson of a class, or an event.
  Every booking takes places of one session. The restaurant, the pool and the yoga class follow the same rule.
- The slots of a day come from the opening hours and are not stored. A slot gets its session with its first booking. The
  blueprint's `facility_slots` would have to be made for months ahead and corrected with every change of the hours.
- Slots follow the clock on the wall at the society, also when the clocks change.

## No overbooking

The database refuses it, whatever the application does:

1. `sessions_not_overbooked` checks that the places taken stay between zero and the capacity.
2. `sessions_do_not_overlap` is an exclusion constraint: one court has one open session at a time. An event that takes the hall
   and a booking of the hall can therefore never both succeed.

So that people get a clear answer and not an error, a booking first locks the court, then the session, the membership, and the
book last. Everything that needs several of them takes them in this order, so two requests never wait for each other. Tests let
many people book the last place at the same moment, and exactly one gets it.

## Waiting list

- Whoever finds a session full can wait. When places become free, the first for whom they are enough gets them, in the same
  transaction, and is told by message and email. The bill is made then.
- **From 2 hours before the start nobody is given a place without asking.** Those who wait are told, and whoever takes it first
  has it. Each club can change the 2 hours.
- Someone who was given a place can return it for free for one hour, because they did not choose the moment.
- Whoever may no longer book is passed over and keeps their turn.

## Cancelling

Everything comes back up to 24 hours before the start, half up to 4 hours before, and then nothing. Each club can change
this. A booking keeps the rules it was made with. When the club cancels, everything comes back. The manager can decide otherwise
for one booking.

A court is closed for repairs only after someone has confirmed that the bookings in that time are cancelled. An event cannot take
a time in which something is booked.
