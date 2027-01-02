# ADR-0082: Bills of shops and others: lower, and online

**Status:** accepted by the owner. Changes [ADR-0068](ADR-0068-shops-steps-parking-and-months.md), where such a bill could only be cancelled as a whole, and was only printed.

## Less to pay

- **Line by line, and a second person always approves**, whatever the amount. The limit for bills of homes does not count here.
- **At most what is still open.** A shop has no account on which too much could wait, as a home has. If too much was paid, undo the payment first.
- **Tax goes down with its line only if somebody enters it.** What the law asks for is a question for the tax adviser.
- **The bill stays as it was sent**, and the reduction stands below it with its reason, which the shop reads too. The books get an entry of their own.
- **A bill that was lowered cannot be cancelled any more.** Take off the rest as well.

## The link

- **No login.** A shop has one person who looks once a month. The office makes a link and sends it itself; the application sends it to nobody.
- **Whoever has the link sees the bills.** So it works for 90 days, can be stopped at once, and shows only bills of this payer that were sent: no names of the office, no entries, no other payers. Nothing can be changed or paid with it.
- **We keep only a hash of it.** It is shown once. A new link ends the old one.
- **The secret stands behind "#" in the address**, which browsers send to no server, so that it is in no log.
- **120 tries in 15 minutes from one network**, then a pause. A link has 256 random bits, so guessing is hopeless anyway. Wrong, old and stopped links get the same answer.
- When it was last opened is shown to the office. Who opened it is not recorded.
