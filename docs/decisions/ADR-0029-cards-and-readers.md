# ADR-0029: Gate cards, and what a reader may decide

**Status:** accepted for Phase 10 (owner approved)

**A reader lets in whoever holds a valid pass or a valid card. Everyone else is sent to the guard.** It applies the same rules as a guard who
scans the same code: the day, the hours, the gate, the number of visits and the list of people who are not let in.

- **Only the QR code.** A reader does not take the six digits, which could be tried one after the other with nobody watching.
- **Only what is happening now.** A reading that is more than 30 seconds old goes to the guard. Whoever held the card has moved on.
- The same card or code twice within 20 seconds at one reader counts once.
- **A visit records the reader instead of a guard.** In the gate log it shows which reader let someone in. Each refusal is recorded too.
- If the barrier then fails, the visit stands and the guard sees both.

## Cards

- A card belongs to a resident **and** a unit. It is valid while that person belongs to the household there, which is asked at each use. When they
  move out it stops by itself, and nobody has to remember to collect it.
- The office gives cards out. The supervisor of the guards and the household itself can block one at once. A blocked card is not opened again: a card
  that is found gets given out anew.
- **Only a keyed hash of the number is stored,** and its last 4 characters so that people can tell cards apart.
- A reader notes who used a card and when. This is kept as long as visits are (ADR-0025). The office, the supervisor and the guards at that gate see it, and
  a household sees when each of its cards was last used.

**Limits.** Cheap cards send the same number to anyone and can be copied. When cards are chosen, choose encrypted ones (such as MIFARE DESFire) and readers that check
them. The hash of a number does not help against that.

## Attendance machines

A machine sends a staff number, a time, and in or out if it knows. Without that, an entry is the opposite of the last one of the same shift. It may come up to 62
days late, because a machine without a connection keeps its entries. Such an entry can be taken out with a reason and never changed, like any other
(ADR-0024). Whether staff agreed to a fingerprint reader, and how long the machine keeps their fingerprints, is between the society and them; a
lawyer should look at it before such a machine is bought.
