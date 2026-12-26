# ADR-0030: Plans, entitlements and our own invoices

**Status:** accepted for Phase 11 (owner approved). The owner still has to enter prices, and an accountant has to say how our invoices show GST.

## Parts and plans

- The product has parts: units and residents (always there), gate, maintenance, accounts, documents, clubs, purchasing, staff and devices. **Every permission
  belongs to one part.** Clubs and purchasing need accounts, devices need the gate.
- A plan is a list of parts with prices. Basic, Standard and Complete are rows, which our staff change without a release.
- **The rule stands in one place.** An account has `full`, `read` or no access to each part, and the check of each permission asks for it (`authorization/policy.go`).
  There is no list of features in the web client: a permission that the plan does not give is missing from `/me`. Background work asks too, and waits
  (ADR-0017) until the part is there again.
- Data of a part that an account loses can still be read. Nothing is deleted.

## From trial to suspension

```mermaid
stateDiagram-v2
  [*] --> trial: 30 days with every part
  trial --> active: a plan was chosen
  trial --> grace: no plan was chosen
  active --> grace: an invoice is late
  grace --> active: paid, or a plan chosen
  grace --> suspended: after 15 days
  suspended --> active: paid, or a plan chosen
```

- **In grace everything works.** The administrator gets emails, and sees it on each screen.
- **Suspended means read-only, and the gate goes on.** Permissions that guards and households need at the gate, for devices and for household help are marked
  `when_suspended`, and so is choosing a plan. The same holds when our staff suspend an account by hand.
- An account without units owes nothing. Its days begin with the first unit.
- Nobody pays for the time in which they could only read. The next period starts on the day they pay.
- The state is worked out from days and invoices, once a day and after each payment or choice. If the worker was down for a week, the result is the same.

## What it costs

- A price is for one unit and one month, with a minimum for each society and month. A year is twelve such months, paid at once.
- Units are counted once a day, for each society. **An invoice says for each society how many units were counted on which day, and at which price**, so anyone
  can work it out again. Its total is the sum of its lines and is not stored.
- A larger plan starts at once and costs the difference for the days that are left. A smaller one, or another term, starts with the next period.
- Units that are added during a paid year are billed from the next month of that year on. Units that are taken away count from the next period.
- A new price counts for whoever starts or renews. An invoice that was sent never changes: a wrong one is cancelled, and replaced if it should be paid.
- Payments are bank transfers that our staff enter. They pay the oldest invoice first, and what is left waits for the next one. The bank's reference stops the same transfer from being
  entered twice.
- **No tax is added.** The invoice has no place for GST until an accountant gives rates and wording.

## Resellers

A reseller is an account of its own. Accounts that came through it are linked to it, and it gets their invoices and chooses their plans. **It sees their
names, plans and numbers of units, and nothing else.** Its customers see their parts but no prices. If the reseller does not pay, the customer is suspended, because
the invoice is for that customer. Commission is not calculated.

**Consequences.** These invoices are ours, not those of a society. They are in the schema `platform` and are never posted to the books of a customer. Our own bookkeeping has to
take them over by hand.
