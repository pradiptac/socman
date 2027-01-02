# Blueprint review

Reviewed 2026-12-25, before any code was written. Input: `docs/master-development-blueprint.md`.
The repository was empty, so there was nothing to reuse or migrate.

**Verdict:** the architecture is sound and buildable. The foundation SQL in §5.4 is not usable as
written, and the phase order has three dependency inversions. Neither blocks Phase 1. Five business
questions need an owner's answer before Phase 2 or Phase 6.

## 1. Defects in the §5.4 SQL

Each row was reproduced against PostgreSQL 16, not found by reading alone.

### It does not load

| # | Failure | Fix |
|---|---|---|
| S1 | `citext` is used but the extension is never created; `identity.users` and 17 dependent statements fail | Drop `citext`; keep the `lower(email)` unique index |
| S2 | `visitor_events` references `visitor_passes(tenant_id, society_id, id)`, which has no unique constraint | Add it (**done, Phase 4**) |
| S3 | `bookings` references `facility_slots` on five columns with no unique constraint | Done in Phase 7: composite foreign keys, and no `facility_slots` (ADR-0021) |
| S4 | `payment_allocations` references `payments` and `invoices` on three columns with no unique constraints | Done in Phase 6: composite foreign keys |

### It loads after those fixes but accepts data the blueprint forbids

| # | Accepted by the schema | Rule broken | Fix |
|---|---|---|---|
| S5 | A legal entity for a tenant and society that do not exist | §0.1 rule 6 | Done in Phase 6: foreign keys on every tenant column |
| S6 | Tenant A's accounting book on tenant B's legal entity | §0.1 rule 6, §5.5 | Done in Phase 6: composite tenant foreign keys |
| S7 | The same journal reversed twice | §5.5 | Done in Phase 6: unique `reverses_id` |
| S8 | A role assignment in tenant A for tenant B's society | §6, §16.2 | Composite foreign key (**done, Phase 1**) |
| S9 | Two passwords for one user | §13.1 | Partial unique index (**done, Phase 1**) |
| S10 | An audit row edited after the fact | §13.4, §20.2 | Trigger plus no `UPDATE` grant (**done, Phase 1**) |

And one that it wrongly rejects:

| # | Rejected by the schema | Fix |
|---|---|---|
| S11 | Any platform role: `tenant_id` is `NOT NULL`, yet `scope_type` allows `platform` | Nullable `tenant_id`, with a check tying null to platform scope (**done, Phase 1**) |

### Missing from the schema

| # | Gap | Resolution |
|---|---|---|
| S12 | No `membership` table, although §2.2 defines it and §2.4 validates context against it | `iam.memberships` (**done, Phase 1**) |
| S13 | No `version` column, although §9.1 requires optimistic concurrency | Added per editable table (**started, Phase 1**) |
| S14 | Refresh token stored on the session row; reuse detection needs history | `identity.refresh_tokens` (**done, Phase 1**) |
| S15 | Outbox has no next-attempt, error or dead-letter columns, though §14 needs them | Added (**done, Phase 1**) |
| S16 | `visitor_events` has no device event ID, device time or offline flag, though §11.2 needs them | **Done, Phase 4** |
| S17 | `visitor_passes` has no OTP hash, although §7.4 requires OTP validation | **Done, Phase 4** |
| S18 | `journal_lines` permits a line with zero debit and zero credit | Done in Phase 6 |

## 2. Contradictions in the text

| # | Contradiction | Resolution |
|---|---|---|
| C1 | §4.4 puts `workers/` and `integrations/` at the root; Go's `internal/` rule stops them importing the backend | Worker is `backend/cmd/worker`; adapters live beside their module in `backend/internal` |
| C2 | §5.3 lists both `finance.journals` and `finance.journal_entries` | Treated as one: `finance.journals` + `journal_lines` |
| C3 | Departments appear in `organization`, `hr` and `club` | `organization.departments` is the only one. Since Phase 8 a department can belong to a club |
| C4 | §5.3 puts `approval_requests` in `finance`, but procurement, HR and resolutions need it | A generic approval component, built in Phase 2 with resolutions |
| C5 | §6.3 uses "Own", "Limited", "Gate-minimum" and similar, which its legend does not define | Mapped to `any` / `own` / `assigned` access; see `rbac-matrix.md` |
| C6 | `role_assignments.club_id` duplicates `scope_type='club'` + `scope_id` | Only the scope columns are kept (**done, Phase 1**, used by clubs since Phase 7) |
| C7 | §10.1 has a `register/` page; §9.2 has no registration endpoint | Invitation-only onboarding (see Q5) |
| C8 | §9.2 has no endpoints for members, role assignments, shifts, committees, meetings, vehicles or support access | Added to OpenAPI in the phase that needs them |
| C9 | §19.1 names `feature/phase-*` branches; this cloud session may only push to its own branch | One commit series per phase; split into your branch model when merging |

## 3. Phase order problems

| # | Problem | Change |
|---|---|---|
| P1 | Phase 3 needs visitor invitations and service requests, whose domains arrive in Phases 4 and 5 | Phase 3 ships dashboard, profile, household, vehicles and notices. Invitations ship with Phase 4, requests with Phase 5 |
| P2 | Phase 2 stores ownership proof and Phase 5 stores photos, but storage arrives in Phase 9 | Move the storage adapter and signed downloads to Phase 2. Versioning and retention stay in Phase 9 |
| P3 | Phase 3 must respect notification preferences, but notifications arrive in Phase 9 | Move the in-app and email channels plus preferences to Phase 3. SMS, WhatsApp and push stay in Phase 9 |

The alternative was to build stubs in Phase 3, which §0.1 rule 12 forbids.

## 4. Questions for the owner

**The owner approved all five recommendations on 2026-12-25.** Q1 and Q2 are built (ADR-0008, ADR-0011). An
accountant still has to confirm Q4 before Phase 6.

| # | Question | Why it matters | Recommendation | Needed by |
|---|---|---|---|---|
| Q1 | Can an owner or occupant exist without a login? | The SQL requires a user account for every owner. Companies, minors and absentee owners often have none | Yes: a person/organisation record, optionally linked to a user | Phase 2 |
| Q2 | When a directly onboarded society later hires a management company, does its data move? | Moving a society between tenants rewrites every row it owns | No: the society stays in its tenant and the manager gets a revocable link | Phase 2 |
| Q3 | Are society dues owed by a unit or by a person? | The SQL bills a person only, so arrears would vanish when a flat is sold | Bill the unit, and name the liable person on each invoice | Phase 6 |
| Q4 | Must a club be its own legal entity? | §5.3 says so, but many clubs are not registered separately | Always a separate book; a separate legal entity only if registered. Confirm with an accountant | Phase 6 |
| Q5 | Can residents sign themselves up? | §10.1 implies yes, §9.2 implies no | Invitation only. Adding a request-to-join flow later is easy | Phase 3 |

Lower-stakes choices to settle in their own phase: what happens when a host does not answer the gate
(settled, section 7), rounding and payment allocation order (settled, section 9), refund tiers (settled, section 10), retention
periods (Phase 9), and payment, SMS and WhatsApp providers (Phases 6 and 9).

## 5. What Phase 2 built differently

| Blueprint | Built | Why |
|---|---|---|
| Endpoints under `/households` | `/occupancies/{id}/members` | A household is the people of one occupancy; a second record would have to be kept equal to it |
| Lists filtered by a society parameter | Nested under `/societies/{societyId}` | The path then says whose data it is, and is checked against the session |
| `resident` as an assigned role | Follows from ownership or occupancy | Former occupants lose access without anyone acting (ADR-0008) |
| Departments | Phase 5 | Nothing uses them before maintenance teams |
| Move-in and move-out *requests* by residents | Phase 3 | They start in the resident's app. Staff record moves today |
| Emergency contacts, identity checks, vehicles | Phase 3 | They belong to the resident profile |
| Messages about notices, meetings and approvals | Phase 3 | The notification channels arrive there (P3). Everything is visible on the home screen |
| Virus scanning of uploads | Phase 9, built | See ADR-0025 |

## 6. What Phase 3 built differently

The owner approved on 2026-12-25: one administrator may record and verify an owner; residents change their phone number
and emergency contacts themselves, while name and ownership go through the office; and notice emails can be turned off,
except for notices that ask for confirmation.

| Blueprint | Built | Why |
|---|---|---|
| Visitor invitations and service requests in the resident app | Phases 4 and 5 | Their domains arrive there (P1) |
| Requests to move | One request also covers a single person joining or leaving | That is what happens most often in a household |
| Profile photo and copies of identity documents | Not built | No stated use, and a copy can leak (ADR-0013) |
| Offline use | Only a page that says there is no connection | Nothing personal may stay on a phone (ADR-0007) |
| Approval timeouts and escalation | Reminder after 2 days, message to the administrator after 5; nothing is decided by itself | Built in Phase 5 (ADR-0017) |

## 7. What Phase 4 built differently

The owner approved on 2026-12-25: without an answer a visitor waits, the guard can phone, and after five minutes the guard
decides and gives a reason; a guard sees names and units and calls without being shown the number; a registered device may
check the passes of the day without a connection; and no photographs until a retention period and the legal side are settled.

| Blueprint | Built | Why |
|---|---|---|
| `visitors` as a table of people | The name is on the pass and the visit | A register of everybody who ever came serves no stated use |
| `visitor_events` with S2, S16 and S17 | `security.gate_events`, `security.passes`, `security.credentials` | A code can be replaced without changing the pass, and household help has codes too |
| `deliveries`, `domestic_help`, `watchlists` | `parcels`, `helpers`, `blocklist` | A delivery that comes in is a visit. Only a parcel that waits is something else |
| `/visitor-passes/validate`, `/visitor-events/…` | Under `/gates/{gateId}/…` | The path says at which gate it happens, and is checked against the shift |
| Resident, vehicle and helper photographs | Not built | See above |
| Calls through the application | The guard's own phone dials, after the resident agreed | Telephony needs a company, which is not chosen yet (ADR-0014) |
| Gate barriers and readers | Phase 10 | The core works with a camera or a hand scanner |

## 8. What Phase 5 built differently

The owner approved on 2026-12-25: a first reply within 1 hour for emergencies, 4 hours for urgent and 1 working day for
normal requests, solved within 4 hours, 1 day and 5 days, which each society can change; a request goes to the team for its
kind, and the supervisor picks the person; the resident confirms, it closes after 3 days without an answer, and can be
opened again for 7 days; approvals are followed up after 2 and 5 days and never decided by time; and up to 5 photos without
their location, seen only by the household and those who handle the request.

| Blueprint | Built | Why |
|---|---|---|
| `tickets`, `work_orders`, `ticket_assignments`, `ticket_comments` | `tickets` with `ticket_updates` | One state machine instead of two that must agree. The updates keep every assignment (ADR-0016) |
| `inspections`, `checklists` | Planned work with steps | An inspection is work with a list of what to look at |
| `amc_contracts`, `warranties` | `contracts` with a kind | They differ only in name: a company answers for equipment until a day |
| States such as "on hold" or "waiting for parts" | A comment | They stop the clock for whoever wants it stopped. Add one when a society needs it |
| Costs and purchase of parts | Phase 8 | They need vendors and approvals by amount |
| Reports on deadlines | Phase 9, built | `maintenance.sla_events` keeps every miss |
| "Offline draft support" | The text a technician types stays on the device | See ADR-0016 |

## 9. What Phase 6 built differently

The owner approved on 2026-12-25: each charge is the same for every unit, by area, or set for each unit, and bills go out
monthly; each line is rounded to the paisa and the total is not rounded; a payment settles the oldest bill first unless it
names another, and the rest stays as credit; the office records payments until the owner chooses a provider; posted entries
are only reversed, and someone else approves every reversal and refund; and late fees and GST stay off until a society
enters rates that its accountant has confirmed. ADR-0003 lists what an accountant still has to confirm.

| Blueprint | Built | Why |
|---|---|---|
| `payment_allocations` and a call to allocate | Allocated when a payment is recorded or a bill is sent | One rule and no second way around it (ADR-0019) |
| `refunds`, `credit_notes` and reversals | `corrections` with a kind | All of them ask, wait for someone else, and post an entry |
| Approval of single invoices | Approval of all the bills of a month | Nobody can check hundreds of bills one by one. The list says what looks wrong |
| `recurring_charges` that send by themselves | Someone prepares the month, someone else sends it | A wrong charge would otherwise reach every owner |
| Online payment and webhooks | Not built | The provider is not chosen. Clearing accounts are ready for it |
| Budgets (§7.7) | Not built | §17.7 does not list them. They belong with purchasing in Phase 8 |
| Importing bank statements | Entries are ticked by hand | Every bank has its own format. Add the first one when a society names its bank |
| PDF files of bills | The browser prints bills, receipts and reports, or saves them as PDF | No second layout to keep equal |

## 10. What Phase 7 built differently

The owner approved on 2026-12-25: residents and owners can join, and each club decides whether to accept others; plans run by
month, quarter or year and are billed in the club's own book; whoever does not pay is reminded, and cannot make new bookings 15
days after the due date unless staff make an exception with a reason; cancelling returns everything up to 24 hours before, half
up to 4 hours before and then nothing, and everything when the club cancels, which each club can change; the first who waits
gets a free place until 2 hours before the start, and after that whoever books first; guests are allowed up to a number and for
a price that each club sets, and the member answers for them; and the restaurant has a menu, table bookings, orders and bills.

| Blueprint | Built | Why |
|---|---|---|
| `facility_slots` made in advance | `club.sessions`, made with the first booking | Opening hours can change without correcting months of slots (ADR-0021) |
| `classes`, `events` and `restaurant_reservations` | `events` with a kind, and tables that are booked like courts | All of them take places in a session, so one rule prevents overbooking |
| `waitlists` | A booking that waits | It becomes a booking without copying anything |
| `check_ins` | The arrival of each person on a booking | It belongs to who was booked |
| `expired` as a status | Worked out from the days that were billed | No job has to run at midnight |
| `invoices` of the finance schema | `club.bills` | Dues are owed by a unit, and these by a member (ADR-0020) |
| "Refund" as one step | Taken off the bill at once, paid back when staff record it | Without an online provider nobody can send money by itself |
| "Club staff and vendor operations" | Staff have roles; the rest comes in Phase 8 | It needs employees and vendors |
| Stock and kitchen screens | Not built | Left out by the owner until Phase 8 |

## 11. What Phase 8 built differently

The owner approved on 2026-12-26: up to ₹10,000 the treasurer approves, up to ₹1,00,000 the treasurer and the president, and above that both
with a resolution of the committee; above ₹25,000 three prices are needed, or a reason; each society can change these; vendors get a login by
invitation and see only what is theirs; someone else approves where a vendor is paid before the next payment; staff check in on their phone
or a supervisor enters it; each society sets its kinds of leave and the supervisor approves; pay is a monthly record and a file for the
accountant, without any legal calculation; clubs buy through the same system with their own approvers and book; the stock of a restaurant
is what came in and what was used; and a budget is one amount for each expense account and year, which only warns.

| Blueprint | Built | Why |
|---|---|---|
| Approval of requisitions | Approval of orders, contracts and bills without either | The price is approved, not the guess (ADR-0022) |
| `approval_steps` | One request after the other, each naming who may not decide | The inbox and the history of Phase 2 stay as they are |
| `vendor_performance` | Worked out from orders, deliveries, ratings and answers | It is always right and nobody has to fill it in |
| `contract_renewals` | A new contract that names the one before | It is approved like any other |
| `designations` | The work of a person as text | Nothing depends on it. What people may do comes from roles |
| `attendance_summaries` | A view | Corrections count at once |
| Salary components and statutory deductions | Added and taken off, each with an explanation | The rules need a specialist first (ADR-0024) |
| Pay posted to the accounts | A file for the accountant | How to post it depends on the same rules |
| Attendance machines, QR and GPS | Phone and supervisor | Machines come in Phase 10. The place is not recorded |
| Kitchen screen | Not built | Left out by the owner until a club asks |

## 12. What Phase 9 built differently

The owner approved on 2026-12-26: whoever adds a document chooses its readers, and sensitive ones record each time they are opened; all
versions are kept, and the office can open older ones; visits are kept 1 year, incidents and maintenance 3 years and accounts 8 years,
each society can change this, and nothing is deleted before a lawyer has confirmed it; there is no company for SMS and WhatsApp yet, so the
connection is built with a simulator; only urgent messages go there, and only to those who agreed; browsers show messages for free; a
society words its messages about bills, reminders and notices itself, and those about security stay fixed; nine reports on the
screen and as a file; a monthly message with a link, never an attachment; and a free virus scanner on our own server.

| Blueprint | Built | Why |
|---|---|---|
| Retention jobs | Periods and a count of what is older | Deleting needs a lawyer first (ADR-0025) |
| Provider adapters for SMS and WhatsApp | The port, a simulator, consent and delivery state | No company was chosen (ADR-0026) |
| Provider webhooks | Not built | They belong to the company that is chosen |
| `analytics` and stored summaries | Reports read the records themselves | They are always right, and fast enough for a society |
| Scheduled reports by email | A link each month | An attachment would leave our control |
| Excel files | CSV that Excel opens | Nothing is missing in it, and no library is needed |
| Preferences for each kind and channel | Email for each kind; devices everything or only urgent; phones only urgent | Few switches that people understand |

## 13. What Phase 10 built differently

The owner approved on 2026-12-26: no make of device is chosen, so the connection is built with simulators and real devices follow; QR readers, card
readers, barriers and attendance machines come first, and number plate cameras, cameras and sensors get the basic connection only; a device may open a gate by
itself for a valid pass or a resident's card, and everyone else needs the guard; when a device or the internet fails the guard carries on by hand; the guard on
shift at that gate and the security supervisor can open a barrier from the app, and each opening is recorded; fingerprints and faces are never stored; of
cameras only a note of which and when is kept, for incidents; number plates only serve to recognise registered vehicles and expected visitors; the
society administrator adds and removes devices, and a removed one stops at once; and after 10 minutes of silence the security supervisor is told, or the
staff manager if it is an attendance machine.

| Blueprint | Built | Why |
|---|---|---|
| "Selected real devices" | Simulators, and one adapter for a format of our own | None is chosen. Each make needs one adapter (ADR-0028) |
| Mutual authentication | Messages signed by both sides | It works through any proxy and without managing certificates |
| Webhooks and polling of devices | The device always calls us | Nothing has to be opened in a society's network |
| Retry and backoff of orders | Repeated until answered, for 15 seconds | A barrier must not open later, for nobody |
| Closing a barrier | Not possible | A barrier that is told to close can hit someone |
| Visits by a guard | By a guard or a reader | The record says who or what let someone in |
| Pictures of cameras in incidents | The camera and the time | The owner does not want recordings here |

## 14. What Phase 11 built differently

The owner approved on 2026-12-26: three plans, Basic with units, residents, notices and the gate, Standard with maintenance, accounts and documents too, Complete with clubs, purchasing, staff
and devices too, which our staff can change; a price for each unit and month with a minimum, entered by the owner, paid monthly or yearly; 30 days of trial with
everything and without payment details; for a late payment reminders, then 15 days in which everything works, then reading only, and nothing is deleted; the gate always keeps working; payment by
bank transfer, recorded by our staff; no GST on our invoices until the accountant gives rates and wording; a reseller gets the invoices for all its customers and bills them itself, without commission; a smaller plan starts with the
next period, and data of lost parts stays readable; a separate installation for those who ask and pay, set up by our staff with a written procedure; and support
staff look into a society only after the customer's administrator agrees, for 24 hours at most, reading only, with every look recorded.

| Blueprint | Built | Why |
|---|---|---|
| Feature flags for each customer | Parts, linked to permissions | One check on the server covers screens, API and background work (ADR-0030) |
| Suspension blocks new operations | It does, except at the gate | People must be able to come in |
| Online payment of subscriptions | Bank transfer only | The owner wants it later |
| Tax on invoices | No place for it yet | Waits for the accountant |
| Commission of resellers | Not calculated | The owner does not want it yet |
| Domains of customers (`tenant_domains`) | With their own installation only | In the shared one, sign-in and cookies rely on one address |
| Name and logo of a customer | Not built | Address, sender, storage, keys and periods are settings already |
| Terraform for dedicated customers | Scripts for one server, tested in CI | No hosting provider is chosen |
| One installation that controls the others | A list that our staff keep | The shared installation should not hold keys to the others (ADR-0032) |
| Support acts as the customer | Support reads with a role of its own | Nobody can act in the name of someone else |

## 15. What Phase 12 built differently

The owner approved on 2026-12-26: hosting in India with a large provider that offers a managed database, which the owner chooses; a test with 200 societies, 50,000 units and
1,000 people at the same time; in a disaster at most 15 minutes of work lost in the shared installation and one day in a separate one, and running again within 4 hours or one
working day; alerts to two named people by email first; our own security checks now, and an independent company before the first real customer; somebody who lost phone and recovery codes, or an
account without an administrator, is helped by two of our staff together, after they checked who it is, and the customer is told; stolen passwords are refused without sending the
password anywhere; a daily copy of the audit trail where nobody can change it; and a start with one or two friendly societies for a month.

| Blueprint | Built | Why |
|---|---|---|
| Penetration test | A review of our own, and a plan for the independent one | Nobody tests their own work well enough |
| Recovery objective demonstrated | In a drill with containers, on every change | No provider is chosen. It is repeated there before the first customer |
| Operational ownership assigned | The places for two names | The owner names them |
| Load test on production hardware | On one small machine | The same reason. The tool and the data are ready |
| Trace of every request to a central place | Only if an address is set | It needs a receiver, which costs money and memory |
| WAF and general limits against floods | Not built | The hosting company offers them |
| Expenses above a limit wait for approval | They are recorded, and others are told | The money has already left. The owner decides |

## 16. What Phase 13 built differently

This phase is not in the blueprint. It comes from the [comparison with MyGate](../product/mygate-gap-analysis.md), except for patrols and parking, which the blueprint names and earlier phases left out.

The owner approved on 2026-12-26: guards on duty, the supervisor and the household's own emergency contacts hear an alarm; the software calls no police or ambulance and shows the numbers; a family is told that a
child leaves only if a parent turned it on, and the guard asks and never holds the child; a visitor stays too long after 4 hours, which each society can change, without guests who stay the night; guards prove a patrol
by scanning a QR code at each point, without tracking; and the household allows its own things to leave, the office those of the society.

| Blueprint or MyGate | Built | Why |
|---|---|---|
| Alarm tells the family | Emergency contacts by SMS, and nobody else at home | Violence at home (ADR-0037) |
| "Mistake" ends an alarm | A guard looks first | Somebody may be made to say it |
| Patrol with position or special tags | Printed QR codes | No tracking, and any phone can read them (ADR-0039) |
| Pass for things with a code | The guard sees it and compares the things | One thing less to carry (ADR-0040) |
| Tower check as a second entry | A second look, recorded | Who is inside is decided at the gate alone (ADR-0038) |
| Photos of visitors and workers, temperature and masks | Left out | No period to keep them; no reason for health data |
| Fees for parking | Not built | Bills already have charges for units. Phase 15 can link them |

## 17. What Phase 14 built differently

It comes from the same comparison. The owner approved on 2026-12-26: Hindi first, then Kannada and Marathi, each read by a native speaker; each person chooses, and the society sets the first one; units, owners,
residents, vehicles and opening balances come from Excel, with all mistakes shown before anything is saved; own roles never hold more rights than their maker has; notices go to all, a building, owners,
tenants or chosen units; and documents of a unit are seen by the office and its people of today, without older ones for later residents.

| Expected | Built | Why |
|---|---|---|
| Everything in three languages | Screens for residents, guards, technicians and members, messages, emails and errors | They are used by people who may read no English. The office follows if it is wanted (ADR-0042) |
| Translations ready for use | Written by us, **not yet read by native speakers** | We cannot judge our own work there |
| Opening balances | Unpaid dues only | Money paid ahead is a payment, and other balances are an opening entry (ADR-0043) |
| Proof for each owner | One confirmation for the whole list | Nobody uploads 500 deeds on the first day |
| Any role for anybody | No rights about access, and none that the maker lacks | Otherwise a role is a way around two people (ADR-0044) |

## 18. What Phase 15 built differently

It comes from the same comparison. The owner approved on 2026-12-26: UPI codes with the society's own address; owners report transfers, which count after the office confirms them; statements from Excel or CSV with
suggestions; discounts and credit notes, and expenses, above the limit only with a second person; deposits apart from income; charges by meter; bills prepared on a chosen day and still approved by a person; a charge for
moving, without blocking a move for dues; own logo, colour and footer; and GST, TDS and the file for Tally only prepared.

| Expected | Built | Why |
|---|---|---|
| Payments matched by themselves | A person confirms every line | A wrong match closes the bill of somebody else (ADR-0050) |
| Expenses above the limit only announced (Phase 6) | They wait | The owner decided (ADR-0046) |
| Tax worked out | Typed in, with who confirmed it | We know no tax rules (ADR-0051) |
| Prices in steps for water and power | One price | It waits until a society needs it (ADR-0049) |
| Tally | A file, **not tried in Tally** | We have no Tally (ADR-0051) |
| Free layout of bills | Logo, one colour, footer | Every bill must show what it has to (ADR-0048) |

## 19. What Phase 17 built differently

Phase 16, online payment, waits for a contract with a payment company. The owner approved on 2026-12-26: any place that the society adds can be booked by residents; approval is a choice for each place; prices by time
and day, with extras, on the next bill; a deposit; free cancelling until a time that the society sets; weekly bookings up to three months ahead with a limit for each home; pausing homes with late dues, off at first;
work given out by itself to the person with the least of it; and lateness heard by the supervisor, then the manager, then the committee.

| Expected | Built | Why |
|---|---|---|
| Places as part of the club | A module of their own | A hall has no members, guests or books (ADR-0052) |
| Pay when booking | On the next bill after it began | Nothing is owed before, and there is no online payment yet (ADR-0053) |
| Deposit before a booking counts | The office sees that it is missing and decides | It is paid by hand, and nobody should lose the hall over a day of delay |
| Limits shared by similar places, waiting list, check-in | Not built | They wait until a society asks |
| The committee hears of everything late | Only of what is not solved | Otherwise nobody reads it (ADR-0054) |

## 20. What Phase 18 built differently

The owner approved on 2026-12-26: polls and surveys now, elections after a lawyer has read the bylaws; started by the committee and the secretary; one answer for each home or person, as the society chooses; owners
for matters of the society and residents for daily ones; secret or not, chosen before; answers can change until the end; the result afterwards for all who could answer; no binding effect; and groups with a named person.

| Expected | Built | Why |
|---|---|---|
| Elections, and votes by share of ownership | Not built | They need the bylaws and the law (ADR-0055) |
| Results while it runs | Only how many answered | Early numbers change what others say |
| Every result is shown | Not a secret one with fewer than five answers | One could guess who said what |
| Residents make groups | The office does | A group speaks for others (ADR-0056) |

## 21. What Phase 19 built differently

The owner approved on 2026-12-26: pets, helpers with ratings, local services, buying and selling, and homes; only for people of the same society; the office removes bad adverts, and three reports hide one until it
decides; only homes where a helper works or has worked rate, others see an average from three ratings on; helpers are found only if they agreed; phone numbers only by choice; no payments; 30 days; and pets seen by the home and the office unless it shares them.

| Expected | Built | Why |
|---|---|---|
| Reviews with words | Stars only | A helper has no login and could not answer (ADR-0058) |
| Any home that registered a helper rates | Only after the gate saw them on three days | It makes rating a stranger harder. The gate does not know for which home they come |
| A directory of companies | Services by neighbours, and some that the office recommends | Selling places to companies needs a contract and a decision by the owner (ADR-0057) |
| The office reads what is written about an advert | It does not | A conversation is private |

## 22. What Phase 20 built differently

The owner approved on 2026-12-27: the app for residents first, then the one for guards; Android first, then iPhone; one app around the screens that exist, with messages and the camera; phones of the gate locked to
the app; the owner's company holds the store accounts; and "CommunityOS" as the name until the owner has checked that it is free. Calls without numbers and automatic calls wait for a telephone company.

| Expected | Built | Why |
|---|---|---|
| Apps in the stores | Apps that can be put there | The accounts belong to the owner, and the stores ask for things that we do not have yet: [apps](../operations/apps.md) |
| Messages through a service of Expo | Straight to Google and Apple | One company fewer that knows who gets a message (ADR-0059) |
| Screens of their own in the app | The web screens | One set to build, translate and test (ADR-0059) |
| An iPhone app for guards | Android only | Only there can an app own and lock a phone (ADR-0060) |
| The iPhone app for residents tried out | Set up, but never compiled | That needs a Mac and Apple's account |

## 23. What Phase 21 built differently

The owner approved on 2026-12-27: people delete their own account, in the app and on a web page, while bills and gate records stay until a lawyer has named the periods; residents block neighbours for adverts and
groups, but not the office; a simple word list, with the office deciding about reports; house rules accepted once; and a draft of a privacy policy that a lawyer confirms.

| Expected | Built | Why |
|---|---|---|
| Everything about a person is deleted | The account and what belongs to it | The records belong to the society, and the periods are open (ADR-0061) |
| A privacy policy | A draft at `/privacy` that says so itself | Only the lawyer can confirm it |
| The office never reads conversations (Phase 19) | It reads one that somebody reported, up to that moment | Otherwise nobody could decide about it (ADR-0062) |
| Blocking hides a person everywhere | Adverts, messages and notices they write to a group | Polls and lists of a group would be wrong otherwise |

## 24. What Phase 22 built differently

The owner approved on 2027-01-01: a warning and no block when a household leaves; agreements for the office, owner and tenant with reminders 60 and 15 days before the end; charges for some homes, while the bill belongs to the unit; prefixes
of bill numbers from the next bill on; late fees proposed back with a second person; payments from Excel; kinds of requests in more detail; and the value of spare parts for information only. Left out: elections, GST and TDS reports, visitor photos and calls.

| Expected | Built | Why |
|---|---|---|
| Every tenant sees the agreement | The main contact of the household | It names rent and people (ADR-0067) |
| Every late payment that was entered late is looked at | Only when nothing was overdue with it | The rest needs a person (ADR-0066) |
| Each year starts again at 1 | One counter, with a prefix | No two bills can have the same number (ADR-0065) |
| A payment file waits for approval | It counts at once | So does a typed payment. One file is saved whole or not at all |
| The value of stock in the books | One price for each part, as last typed | What it is worth in the accounts is a question for the accountant |

## 25. What Phase 23 built differently

The owner approved on 2027-01-02: parking fees and shops in the books of the society, off until prices are entered; steps and months that each society sets; twelve hours for the first in line; repairs by skill and shift, or else the least work
as before; visitors who ask with a code, while the home agrees and the guard decides; and a start page that each person arranges. Left out again: elections, GST and TDS reports, visitor photos and calls.

| Expected | Built | Why |
|---|---|---|
| A bill of a shop can be lowered | Only cancelled as a whole | It is rare, and one way less to make a mistake (ADR-0068) |
| Shops see their bills in the app | The office prints them | They have no login, and nobody asked for one |
| Steps for a month | Steps for one bill | Readings are not on the first of each month (ADR-0068) |
| The code of a gate is safe | Everybody can photograph it | So the home is told, the guard looks, and the office can change it (ADR-0071) |
| A visitor sees the answer on the phone | The guard tells them | Otherwise one could find out who is at home |
| The start page is free | What waits for the person stays | Nobody should miss a visitor because of an old choice (ADR-0072) |

## 26. What Phase 24 built differently

The owner approved on 2027-01-02: marking who came, as a choice for each place; a pause without a charge for homes that often cancel late, off at first; a new code each day, as a choice for each pass; the pay of household help as a private record of the
home; fixed deposits with reminders 30 and 7 days before the end; advances for one purpose; bills of a month from Excel with a second person; and small shops inside one society. Left out again: elections, GST and TDS reports, visitor photos and calls.

| Expected | Built | Why |
|---|---|---|
| A missing mark means that nobody came | It means nothing | A busy guard would punish a home (ADR-0073) |
| A daily code needs only the first message | The visitor opens a link each day | Otherwise we would have to send a message each day (ADR-0074) |
| Days off lower the wage by themselves | The home enters an amount | What a day off costs is between the two (ADR-0075) |
| Interest of a fixed deposit grows in the books | It counts when it was paid | So the owner decided. The accountant can ask for more (ADR-0076) |
| A reported shop disappears after some reports | The office decides | It is somebody's trade (ADR-0077) |
| The office sees orders | It sees shops only | An order is between two neighbours (ADR-0077) |

## 27. What Phase 25 built differently

The owner approved on 2027-01-02: half a second stays the aim for 1,000 people at once; an automatic test plays a month of a society of 200 homes; approved pay goes into the books as an entry that a second person posts, without deductions; the value of spare parts too, off at first; the
office cancels later bookings of a home that leaves, after confirming; Hindi for the office, and no other language; and one letter each for the lawyer, the accountant and the translators. Left out again: online payment, elections, GST and TDS reports, visitor photos and calls.

| Expected | Built | Why |
|---|---|---|
| Faster queries make it fast | Most came from the settings of PostgreSQL and from the rules that keep societies apart | So the settings are part of an installation now ([load test](../operations/load-test.md)) |
| Each use of a part is an entry | One entry a month | Nobody can check hundreds of small ones (ADR-0079) |
| Parts have the price at which they were bought | The price of today | The store knows no other. The accountant has to say if it is enough |
| Pay by name in the books | One total | Who reads the accounts has no reason to know it (ADR-0078) |
| All bookings of a home can be cancelled | Not those at clubs | They belong to a member (ADR-0067) |

## 28. What Phase 26 built differently

The owner approved on 2027-01-02: reports of problems go to the office, which can pass one on to us; a list of first steps that ticks itself off and blocks nothing; help in plain words on the most important screens; meter readings from Excel; lower bills for
shops with a second person, and a link of 90 days to their own bills; and a file with one's own data after the password. Left out again: online payment, elections, GST and TDS reports, visitor photos and calls.

| Expected | Built | Why |
|---|---|---|
| A report shows what was on the screen | The address and the time only, and a picture if the person adds one | A screen holds data of others (ADR-0080) |
| We see who reported | Only the office does | We need the fault, not the person (ADR-0080) |
| A bill of a shop can go below what was paid | At most what is open | It has no account for what is too much (ADR-0082) |
| The application emails the link | The office sends it | Nobody has to confirm the address of a shop first (ADR-0082) |
| The copy holds everything about a person | Not the audit trail, and no files | The first names others; the second are in the application already (ADR-0083) |

## 29. What Phase 27 built differently

The owner approved on 2027-01-02: letters whose wording the office confirms, with a code to check them; the papers of the annual meeting and who came, without saying whether it is valid; handing over an office with two confirmations and no change of access; a calendar
that shows only what one sees already; a search for the office that stores nothing; and the English left in files. Left out again: online payment, elections, GST and TDS reports, visitor photos and calls.

| Expected | Built | Why |
|---|---|---|
| The server makes a PDF | The browser does, from a page made for paper | It shapes the letters of Indian languages correctly (ADR-0084) |
| Whoever checks a letter sees whom it is about | Only that it is genuine, with its title, number and day | The code can be found by others (ADR-0084) |
| Club bills stop a letter that nothing is unpaid | Only what is owed to the society does | A club keeps its own books (ADR-0084) |
| The papers follow the accounts | They stay as they were | Owners talk about what they have read (ADR-0085) |
| Handing over ends the old access | It shows it | Nobody should be locked out by accident (ADR-0086) |
| A calendar to subscribe to | One entry at a time | Its address would work for anybody who finds it (ADR-0087) |

## 30. What Phase 28 built differently

The owner approved on 2027-01-02: tasks of the office that owners do not see; renovation work with names only and hours of each society; one pass for a group; the logo of the society, with the colours as they are; names of roles, accounts and Excel templates in the
reader's language; numbers for us during a trial, without names; and a limit on requests that never holds up an alarm. On the same day the owner added a link to a video meeting, and decided: **"Elections should not keep waiting for the lawyer"**, and **"all partly
features need to be full"**. Both belong to the next phase: elections, suggestions, voting in the annual meeting, a page for each special fund, events of the society, contacts of office and committee, and thanks to people. This replaces what ADR-0055 and sections 18 to
29 say about elections waiting for a lawyer. Left out again: online payment, GST and TDS reports, visitor photos and calls.

| Expected | Built | Why |
|---|---|---|
| The permission letter opens the gate | The work does; the letter can be written from it | Not every society wants a letter (ADR-0089) |
| A changed list of workers is allowed again | The home changes it alone | Workers change every day (ADR-0089) |
| A reminder each day for what is late | One before and one after | Too many messages are turned off (ADR-0090) |
| The logo is everywhere | Not on pages without signing in | It would make a forged page look genuine (ADR-0091) |
| We see who got stuck | How often, and where | Nobody needs the person (ADR-0092) |
| One count for all servers | Each process counts alone | Faster, and no new point of failure (ADR-0093) |

Tax, cooperative-society and DPDP rules need qualified legal review, as §13.5 already says. No such
rule is assumed in this repository.
