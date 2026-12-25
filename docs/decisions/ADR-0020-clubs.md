# ADR-0020: Clubs

**Status:** accepted for Phase 7

## A unit of its own

- A society can have any number of clubs. Each has its own plans, rules, facilities, staff, bills and book. Nothing is shared
  but the register of residents.
- **Roles of a club name the club.** A role of the society reaches a club only where a permission is marked
  `inherits_to_club`: to see it, its members and its bookings, and never its bills or accounts. A role of a club reaches
  nothing of the society, and nothing of another club.
- The society adds a club and gives someone the role of its manager. From then on the club looks after itself.
- **A club opens its own book.** Until then nothing can be charged. The book belongs to the legal entity of the society
  unless the club is registered itself (ADR-0003).

## Memberships

- One membership covers one person, the people of a home, or a group. The main member signs for the others and pays. Residents
  ask, and the club decides; the office can also add someone.
- Only people who own or live in a unit today can join, unless the club accepts others. Others have no login, so the club acts
  for them.
- **Whether someone is a member today is worked out, not stored.** It follows from the status and the terms that were billed.
  An expired membership therefore stops at midnight at the society, even when no job runs.
- Terms follow each other without a gap. Renewal is possible from two weeks before the end, and nothing renews by itself.
- A bill that stays open for 15 days after its due date stops new bookings, including those from a waiting list. What was
  booked before still counts. The office can make an exception until a day, with a reason. Each club can change the 15 days.
- Suspending or ending a membership closes the door at once. Ending it cancels its bookings and takes their price off. What was
  paid for the rest of a term is not returned by itself; the office can take something off the bill.
- **The card is a signed QR code.** It names the person and a version, and nothing of it is stored. A new card makes the old
  one worthless. The answer always comes from the membership as it is now, never from the card.

## Bills

- The member owes the club, not the unit as in ADR-0019. **Each bill is for one thing:** a term, a booking, a place at an event
  or an order. There is no credit that moves between bills.
- What happens to a bill later is a row beside it: a payment, something taken off, money paid back, or one of these undone. Each
  row posts its entry in the club's book in the same transaction. A trigger keeps the sums, and checks refuse whatever does not
  add up.
- Cancelling takes the price off by the rules that held **when it was booked**. If more was paid than is left to pay, the club
  owes the difference until staff record that they paid it back.
- The desk takes payments and pays back what the club already owes. Only the manager and the accountant can take something off a
  bill or undo a payment.
- Income counts on the date of the bill, also for a membership of a year. Bills carry no tax. Both are for the accountant to
  confirm (ADR-0003).

## Restaurant

Its tables are booked like courts. An order holds the price of each dish as it was then, and becomes a bill when it is closed. A
member can pay later with their other bills; everyone else pays at once.
