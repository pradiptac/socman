# ADR-0014: Gates, visitors and what happens there

**Status:** accepted for Phase 4 (owner approved what happens without an answer, what a guard sees, and no photographs)

- **A pass is a permission; a visit is one arrival; an event is what happened.** Passes and visits change state.
  Events are only added: the table refuses changes, and the application has no grant to make them.
- **A code is a random token for the QR code and six digits to say aloud.** Only keyed or plain hashes are stored, so a
  code is shown once and can be replaced but never looked up. Six digits are few: they are unique among the current codes
  of a society, and a guard who enters too many wrong ones has to wait.
- **The link to a pass carries the token after the `#`**, which browsers send to nobody. The page works without an account.
- **Guards work during a shift at a gate of their role.** Every entry names the guard, the gate and the time of the
  server. A guard has one shift at a time, and one gate's guard gets 404 for another's.
- **Nobody comes in by silence.** A household has five minutes to answer for a visitor without a code. Then the guard may
  let them in with a reason. That, an emergency and every breach found after work without a connection is flagged for a
  supervisor, who writes down what they found. Nobody reviews what they did themselves.
- **A guard sees names and units, never contact details.** They can phone a household only while a visitor waits for its
  answer, and only someone who agreed to that. Each call is audited. Until a company for telephony is chosen, the guard's own
  phone dials, so its call list shows the number. That is why it needs consent, and the screen says so.
- **A pass, household help and parcels belong to one household**, not to the unit. Whoever moves in later neither reads
  nor inherits them (`property.unit_hosts`), and passes stop working on the day the household ends.
- **People who are not let in are recognised by phone number or vehicle**, not by name, which others share. Guards learn
  that someone is refused, not why. Phone numbers are encrypted, and compared through a keyed hash.
- **The core knows no gate device.** The browser reads QR codes with any camera, and a hand scanner that types also
  works. Barriers and readers are Phase 10.
- **No photographs, and no copies of documents**, until somebody has decided how long they are kept and on what legal
  ground. The same decision is open for the visitor log itself, which is kept without an end for now.
- **Someone who works for several households gets a new code only from the office or the supervisor** (added in Phase 12). A phone number is enough to register them for one more
  household, which must not be able to take the card away from the others. A household sees only the days since the person came to it.
