# What CommunityOS does, and for whom

The short version. The [blueprint](../master-development-blueprint.md) has the full plan, the [review](../architecture/blueprint-review.md) what became of it, and the
[comparison with MyGate](mygate-gap-analysis.md) what is still missing.

## Whom it is for

| Person | Needs above all |
|---|---|
| Resident, owner | To know who comes, what is owed and when something is repaired |
| Guard | To let the right people in within seconds, also without internet |
| Office, manager | One place instead of paper, spreadsheets and chat groups |
| Committee | To decide, and to show afterwards how it was decided |
| Treasurer, accountant | Books that agree, and no surprises at the audit |
| Technician, staff, vendor | Their work and nothing else |
| Management company | Several societies, without mixing them |
| We | Customers who pay, and who never have to fear for their data |

## What it has to do

| Area | It is right when |
|---|---|
| Customers and roles | Nobody sees another customer or society. Each role can do what it needs and no more |
| Units and residents | It is known who owned and who lived where on any day. A list from Excel is saved whole or not at all, and all its mistakes are shown |
| Gate | A pass lets in once if it is for once; the gate works without internet and without a paid plan |
| Safety | An alarm reaches guards on duty, tells the person who comes, and never claims to have called the police or an ambulance |
| Maintenance | Each request has someone who works on it and a time by which it is done |
| Accounts | Both sides of every entry agree; nothing posted can be changed; no payment counts twice; what an owner or a file says counts only after a person confirmed it |
| Polls and groups | An answer counts once for each home or person; in a secret poll nobody learns who chose what; the screen says that it is no legal vote |
| Adverts, pets, helpers | Only the same society sees them; the third report hides an advert; a helper is found only after agreeing; the app takes no money |
| Shared places | A time is never given twice; the price is what the person saw; only the office sees who booked |
| Clubs | A place is never given twice; money of a club stays apart from that of the society |
| Purchasing and staff | Nobody approves what they asked for, or anything about themselves |
| Languages | Residents, guards and technicians never need English for a screen, a message or an error |
| Documents and messages | Only its readers open a document; urgent messages arrive, and we know when they do not |
| Devices | They only let in who has a valid pass or card, and never stop a gate from being opened by hand |
| Our business | Plans, trials, invoices, and support that looks only when the customer agrees |

## How well

- 200 societies, 50,000 units and 1,000 people at once, with 95 of 100 ordinary answers within half a second: [load test](../operations/load-test.md).
- At most 15 minutes of work lost in a disaster, and running again within 4 hours: [ADR-0036](../decisions/ADR-0036-disaster-recovery.md).
- Usable with a keyboard, a screen reader and on a small phone (WCAG 2.2 AA). Checked in the browser tests.
- 99.9 % of the time available is the aim, not yet a promise.

## What it does not do on purpose

Faces, fingerprints and video; health data; legal and tax rules that nobody qualified has confirmed; deleting records before their period is confirmed; deciding at the gate in place of a guard.
