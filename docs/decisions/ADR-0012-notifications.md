# ADR-0012: Notifications

**Status:** accepted for Phase 3 (owner approved which emails can be turned off)

- **Announce with the change, deliver later.** A module calls `notification.Announce` in the transaction that makes
  something true. The worker then works out who may read it *now*, puts one message in each inbox and queues one email
  per person. A failing mail server never blocks or repeats the change itself.
- **One message per person and event**, held by a unique key. Handling an event again adds nothing.
- **Each email is an event of its own**, with its own retries. One bad address does not hold up the rest or send theirs
  twice. Whoever publishes notices sees how many emails failed and can send those again.
- **The app always shows everything; people choose their emails** per society: notices, meetings, decisions. Two kinds
  are always sent: notices that ask for confirmation, and answers to a person's own requests.
- **Checked again at send time.** A retry may come days later. Nobody gets an email who has left, who has turned that
  kind off since, or about a notice that was withdrawn.
- **An email says that there is something to read, not what.** It holds the title and a link. A mailbox is outside our
  control and outlasts a person's time in the society.
- **Links name the society** (`?society=`), because someone may be working in another one. The web client then offers to
  change; it never changes by itself.
- It crosses tenants, because staff of a management company belong to another account. So the handlers use system
  transactions, and the audience query is the only place that decides who is told.

Messages to devices and phones, urgent messages and the society's own words are in ADR-0026. Removing old messages waits for the
periods that a lawyer has to confirm (ADR-0025).
