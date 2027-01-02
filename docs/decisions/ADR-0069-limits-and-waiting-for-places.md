# ADR-0069: Limits for similar places, holidays, and waiting for a time

**Status:** accepted. Extends [ADR-0052](ADR-0052-shared-places.md).

- **A group of places has one limit** for each home and month. The limit of a single place still counts as well. A place is in one group at most.
- **Holidays of a place are closures** of whole days, with the name of the day. They can be taken from the list of the helpdesk, but are
  a copy: a place can be open on a day when nobody repairs.
- **Who wants a time that is taken can wait for it.** When it becomes free, the first in line gets a message, and it is **kept for 12 hours**,
  or until it starts. Then it goes to the next. Nothing is booked, and nothing is to pay, before the home books.
- **Who may not book gets no offer**, such as a home with late bills or at its limit, but keeps its place in the line. Every hour
  the application looks whether that has changed.
- **A time that is kept counts as taken for everybody else**, also for the office. The office can take the home out of the line.
- **The line belongs to the household.** Who moves out leaves it. A home waits for at most ten times at once.
- The line of a club (ADR-0021) gives a place to whoever is fastest. Here the time is kept, because a hall is booked for a celebration and somebody has to ask the family first.
