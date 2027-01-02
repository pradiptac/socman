# Roles and permissions

Roles, permissions and the links between them are rows in `iam.*`, seeded by migration. The database
is authoritative; read the live registry from `GET /api/v1/iam/roles` and `/iam/permissions`.

## How a decision is made

A request is allowed only if every step passes:

1. The session is live and the user active.
2. The resource is inside the session's tenant and society.
3. The plan of the account has the part that the permission belongs to. Of a part that it lost, it can still read (ADR-0030).
4. The tenant and society are not suspended, or the action only reads, or it is one that goes on: the gate, and choosing a plan.
5. A visit of support staff only reads (ADR-0031).
6. No deny policy matches.
7. Some assignment grants the permission, its scope covers the resource, its dates are current, its
   membership is active, and its access condition holds. If its role requires MFA, it counts only in
   an MFA-verified session.

| Access | Meaning | Blueprint wording it covers |
|---|---|---|
| `any` | Everything in the scope | F, V, "Facility scope", "Member scope" |
| `own` | Only records the user owns | "Own", "Own bills", "Own report" |
| `assigned` | Only records assigned to the user | "Assigned", "Own shift" |

"Limited" and "Gate-minimum" describe hidden fields, not hidden rows. They are narrower response shapes: the gate has its
own, without contact details.

## Scopes

Platform, tenant, society, department, building, unit, gate, club, facility, assigned resource.
A wider scope covers a narrower one, with two exceptions:

- **Platform scope covers only `platform.*` permissions.** Platform staff cannot read customer data.
- **Tenant and society scopes stop at a club's edge**, unless the permission is marked
  `inherits_to_club`. This keeps a society treasurer out of club books. Oversight is marked: seeing clubs, their
  memberships and bookings. So is what guards and residents need in every club: checking a card, asking to join, booking, and
  reading one's own bills.

## Decisions taken on the §6.3 matrix (please confirm)

| Cell | Blueprint | Seeded |
|---|---|---|
| Society admin, society accounting | "Configured" | No access; grant the accountant role explicitly |
| Society admin, club accounting | "No default" | No access |
| President and treasurer, procurement approval | "A if policy" / "A financial" | `procurement.purchase_order.approve`; thresholds in Phase 8 |
| Guard, resident directory | "Gate-minimum" | No access. They find a unit by number or name at their gate, and see names only |

Roles from §3 without a seeded template are added with the module that gives them something to do.

## Added in Phase 2

| Permission | Allows | Given to |
|---|---|---|
| `society.committee.participate` | Read drafts of resolutions and committee meetings | Society admin, president, secretary, treasurer, committee member, internal auditor |
| `society.management.manage` | Give an outside company access, and end it | Tenant admin, society admin |
| `tenant.organization.manage` | Companies inside an account | Tenant admin |
| `tenant.management.manage` | Accept a society of another account and send people | Tenant admin |

- **`resident` cannot be given.** Whoever owns (verified) or lives in a unit today has it, for that unit.
- **A society admin records and verifies owners.** The audit trail shows when one person did both.
- **Resolutions need two people:** society admin or secretary drafts, president or society admin approves, and never
  the person who asked.
- Reading resident contact details needs `resident.profile.view`. The treasurer and accountant see names and units only.

## Added in Phase 3

| Permission | Allows | Given to |
|---|---|---|
| `resident.self.view`, `resident.self.manage` | Their own details, phone number and what neighbours see | Resident (own) |
| `resident.directory.view` | The neighbours who chose to be listed | Resident |
| `resident.emergency_contact.view` | Whom to call in an emergency | Resident (own), society admin, president, secretary |
| `resident.emergency_contact.manage` | Change them | Resident (own), society admin |
| `resident.identity.verify` | Record that an identity document was seen | Society admin |
| `resident.vehicle.view` | Registered vehicles | Resident (own and household), society admin, president, secretary |
| `resident.vehicle.manage` | Register and remove vehicles | Resident (own), society admin |
| `property.move_request.view` | Requests about households | Resident (own), society admin |
| `property.move_request.create` | Ask for a change of a household | Resident (own units) |
| `property.move_request.decide` | Approve it or turn it down | Society admin |

- **A society admin who also lives there may decide their own request.** They could record the same change without
  asking, so it gives them nothing more.
- **Messages and email settings need no permission.** Everyone reads what they were told themselves.
- Staff of the office have no access to the directory. They have the register.

## Added in Phase 4

| Permission | Allows | Given to |
|---|---|---|
| `security.gate.view` | Gates | Gate guard (own gate), security supervisor, society admin |
| `security.gate.manage` | Add, rename and close gates | Society admin |
| `security.shift.view`, `security.shift.manage` | Who works where; end the shift of someone else | Security supervisor, society admin |
| `security.device.manage` | Let a device work without a connection, and withdraw it | Security supervisor, society admin |
| `security.blocklist.manage` | Decide who is not let in, with the reason; block household help | Security supervisor, society admin |
| `security.override.review` | Review exceptions at the gates | Security supervisor, society admin |
| `security.parcel.view` | Parcels | Resident (own), gate guard, security supervisor, society admin |
| `security.parcel.record` | Take in and hand over parcels | Gate guard, security supervisor |
| `visitor.contact.view` | The phone number of a visitor | Security supervisor, society admin |
| `resident.helper.view`, `resident.helper.manage` | Household help | Resident (own), security supervisor, society admin |

- **`gate_guard` belongs to one gate**, which is chosen when the role is given. Someone who works at two gates gets it twice.
- **At a gate, permission is not enough:** entries, exits and parcels also need an open shift there.
- **A guard no longer has `society.notice.view`.** Notices belong to the society and the role to a gate, so it never worked.
- **Nobody reviews an exception of their own.**
- A supervisor may answer for a household, and must say why. The household can read it.

## Added in Phase 5

New role: **`maintenance_supervisor`** runs one maintenance team. `technician` and `maintenance_manager` can count for one
team or for the whole society, which is chosen when the role is given.

| Permission | Allows | Given to |
|---|---|---|
| `society.department.view`, `society.department.manage` | Teams and who works in them | View: maintenance supervisor. Both: maintenance manager, society admin |
| `society.approval.oversee` | Be told when nobody decides a request | Society admin |
| `maintenance.category.view` | The kinds of requests | Everyone who can ask, work or read |
| `maintenance.settings.manage` | Kinds, working time, holidays, deadlines | Maintenance manager, society admin |
| `maintenance.ticket.view` | Requests | Resident (own), technician (assigned), supervisor (team), maintenance manager, society admin, president, secretary, treasurer |
| `maintenance.ticket.create` | Ask for a repair | Resident (own), supervisor (team), maintenance manager, society admin |
| `maintenance.ticket.assign` | Give work to someone, change or cancel it | Supervisor (team), maintenance manager, society admin |
| `maintenance.ticket.work` | Start and finish work, check steps, record time and parts | Technician (assigned), supervisor (team), maintenance manager |
| `maintenance.ticket.close` | Confirm or reopen | Resident (own), supervisor (team), maintenance manager, society admin |
| `maintenance.asset.view`, `maintenance.reading.record` | Equipment, and what its meters show | Technician (only where they have work), supervisor (team), maintenance manager, society admin; president and treasurer read |
| `maintenance.asset.manage` | Add, edit and retire equipment | Maintenance manager, society admin |
| `maintenance.plan.manage`, `maintenance.contract.manage` | Regular work; contracts and warranties | Maintenance manager, society admin |
| `maintenance.part.view` | Spare parts | Technician, supervisor, maintenance manager, society admin |
| `maintenance.part.manage` | Receive and correct stock | Maintenance manager, society admin |

- **Permission is not enough to confirm work.** A request of a resident is confirmed by the resident, other work by someone
  who did not do it.
- **Notes, time and parts are for staff.** A resident who also works in maintenance sees them on the requests of the team,
  not because the request is theirs.
- `club_manager` has permissions here too. They count for a club, so they do nothing until clubs exist (Phase 7).
- The lists of kinds and of parts belong to the whole society, so every technician reads all of them.

## Added in Phase 6

| Permission | Allows | Given to |
|---|---|---|
| `finance.book.manage` | Open the books, set their rules, close and open months | Treasurer |
| `finance.account.manage` | Accounts, bank accounts, charges and taxes | Treasurer, accountant |
| `finance.invoice.view` | Bills, payments and dues | Resident (own), treasurer, accountant, president, internal auditor |
| `finance.invoice.create` | Prepare bills and ask for approval | Treasurer, accountant |
| `finance.invoice.approve` | Send bills that someone else prepared | Treasurer, president |
| `finance.payment.record`, `finance.expense.record` | Record what came in and what was paid | Treasurer, accountant |
| `finance.bank.reconcile` | Compare the books with the bank | Treasurer, accountant |
| `finance.journal.view` | Entries | Treasurer, accountant, internal auditor |
| `finance.journal.create`, `finance.journal.post` | Write an entry by hand, and post it | Treasurer, accountant |
| `finance.correction.view` | Corrections and refunds | Treasurer, accountant, president, internal auditor |
| `finance.correction.request` | Ask for one | Treasurer, accountant |
| `finance.correction.approve` | Approve one that someone else asked for | Treasurer, president |
| `finance.report.view` | Reports, expenses and bank balances | Treasurer, accountant, president, secretary, internal auditor |
| `finance.report.export` | Download all entries | Treasurer, accountant, internal auditor |

- **Nobody approves their own.** This holds for bills, corrections, refunds, and entries above the limit; for corrections and
  refunds the database refuses it too. A society needs two of accountant, treasurer and president to work.
- **"Own" bills are those of units someone owns today** (ADR-0019). Tenants see none.
- **A society admin has no access to the accounts.** They can give someone the role of treasurer, but not to themselves.
- None of these permissions reaches a club. Its books need a role of the club.

## Added in Phase 7

| Permission | Allows | Given to |
|---|---|---|
| `club.club.view` | See a club, its plans, facilities and events | Everyone who works in it, resident, society admin, treasurer |
| `club.club.create` | Add clubs | Society admin |
| `club.settings.manage` | Rules, plans, facilities, events, menus | Club manager |
| `club.membership.apply` | Ask to join, and look after one's own membership | Resident (own) |
| `club.membership.view` | Memberships | Resident (own), everyone who works in the club, society admin, treasurer |
| `club.membership.manage` | Decide, renew, suspend and end memberships, and make exceptions | Club manager |
| `club.membership.check` | Read the card of a member | Gate guard, club manager, receptionist, restaurant staff |
| `club.booking.view`, `club.booking.create` | Bookings | Resident (own), club manager, receptionist, restaurant staff. Only to see: accountant of the club, society admin, treasurer |
| `club.booking.checkin` | Record who came | Club manager, receptionist, restaurant staff |
| `club.booking.approve` | Cancel with another refund than the rules say | Club manager |
| `club.order.manage` | Orders in the restaurant | Club manager, receptionist, restaurant staff |
| `club.bill.view` | Bills of a club | Resident (own), everyone who works in the club |
| `club.payment.record` | Take payments, and pay back what the club owes | Everyone who works in the club |
| `club.accounting.view`, `club.accounting.manage` | The book of the club, taking something off a bill, undoing a payment | Club manager, club accountant |

- **Roles of a club are given for one club:** `club_manager`, `club_accountant`, `club_receptionist`, `club_restaurant`. They
  reach nothing of the society, and nothing of another club.
- **"Own" is every membership someone is on.** Only the main member can change who is on it or renew it.
- Restaurant staff can find members, because an order or a table can be for one.
- A society admin sees who is a member and what is booked, but no bills and no accounts of a club.
- Corrections and refunds in the book of a club follow ADR-0018: someone else has to approve. A club needs a manager and an
  accountant for that.

## Added in Phase 8

| Permission | Allows | Given to |
|---|---|---|
| `procurement.requisition.create` | Ask for something | Society admin, secretary, maintenance manager, purchasing manager, all who work in a club except its accountant |
| `procurement.requisition.view`, `procurement.purchase_order.view` | Requests and orders | Committee, office, accountants, auditor. Only their own: maintenance manager, reception and restaurant of a club |
| `procurement.requisition.decide`, `procurement.purchase_order.manage` | Accept requests, ask for prices, make orders | Society admin, purchasing manager, club manager |
| `procurement.purchase_order.approve` | The first approval | Treasurer, club accountant, club manager |
| `procurement.purchase_order.confirm` | The second approval | President, club accountant, club manager |
| `procurement.vendor.view`, `procurement.vendor.manage` | See vendors; add, change, block and invite them | See: committee, office, accountants, auditor. Change: society admin, purchasing manager, club manager |
| `procurement.vendor.approve` | Approve vendors and where they are paid | Society admin, treasurer, president, club manager, club accountant |
| `procurement.contract.view`, `procurement.contract.manage` | Contracts | Like vendors |
| `procurement.receipt.record` | Write down what arrived | Society admin, purchasing manager, club manager. For what they asked for: maintenance manager, reception and restaurant of a club |
| `procurement.bill.record` | Enter bills of vendors | Society admin, purchasing manager, accountants, club manager |
| `procurement.bill.approve` | Approve bills | Treasurer, club manager, club accountant |
| `procurement.bill.pay` | Record payments to vendors | Treasurer, accountants, club manager |
| `procurement.settings.manage` | Change the limits | Society admin, club manager |
| `procurement.portal.view`, `procurement.portal.use` | See and send what belongs to one's own company | Vendor (own) |
| `finance.budget.manage` | Set the budget | Treasurer |
| `hr.employee.view`, `hr.employee.manage` | Records of staff | Staff manager, society admin, club manager. Only to see, and without pay or documents: supervisors, for their people |
| `hr.roster.manage` | Plan shifts | Staff manager, society admin, club manager |
| `hr.attendance.record`, `hr.leave.approve` | Enter times, decide leave | Staff manager, society admin, club manager; supervisors, for their people |
| `hr.payroll.view`, `hr.payroll.manage` | What staff earn, and the monthly pay | Staff manager, club manager. Only to see: accountants |
| `hr.payroll.approve` | Approve the total of a month | Treasurer, club accountant, club manager |
| `hr.summary.view` | How many work here and how many are here today | Committee, treasurer, society admin, staff manager, club manager |
| `hr.self.view`, `hr.self.use` | One's own shifts, times, leave and pay | Employee (own) |

- **New roles:** `purchasing_manager` and `hr_manager` are assigned. `vendor` and `employee` follow from a record and cannot be assigned.
- Holding two steps does not mean taking two steps. Whoever asked, ordered or approved before is barred from the next one (ADR-0022).
- **A society admin prepares purchases and cannot approve them.** They no longer hold `procurement.purchase_order.approve`, nor does the
  president, who has the second step.
- A society admin keeps the records of staff but does not see what anyone earns.
- Nobody uses any of the `hr` permissions on their own record.

## MFA

Required for: all platform roles, tenant admin, society admin, treasurer, accountant, club accountant, club manager,
purchasing manager, staff manager.

## Added in Phase 12

| Permission | Allows | Given to |
|---|---|---|
| `platform.recovery.view` | See who asked to be let back in, and what became of it | Super admin, operations, support, platform auditor |
| `platform.recovery.request` | Ask, after checking who it is | Super admin, operations, support |
| `platform.recovery.approve` | Agree to what a colleague asked | Super admin, operations |

- Nobody approves what they asked for, or anything about themselves. The database refuses it too (ADR-0033).

## Added in Phase 11

| Permission | Allows | Given to |
|---|---|---|
| `platform.billing.view` | Plans, usage and invoices of all customers | All platform roles except support |
| `platform.billing.manage` | Record payments, cancel invoices, choose a plan for a customer, link customers to a reseller | Super admin, platform accounts |
| `platform.plan.manage` | Plans, prices, and what stands on the invoices | Super admin |
| `platform.support.view`, `platform.support.request` | See the visits of support staff; ask for one | See: all except platform accounts. Ask: super admin, support |
| `platform.installation.view`, `platform.installation.manage` | The list of separate installations | See: also the auditor. Both: super admin, operations |
| `tenant.subscription.view`, `tenant.subscription.manage` | Plan, usage and invoices; choose the plan, for a reseller also those of its customers | Tenant admin; the tenant auditor sees |
| `tenant.support.view`, `tenant.support.decide` | Visits of support staff; agree and end them | Tenant admin; the tenant auditor sees |

- **New roles:** `platform_billing` for the accounts of the platform, and `support_visitor`, which comes with a visit that the customer agreed to and cannot be given by hand.
- **Each permission belongs to one part** (`iam.permissions.module`), and those that go on while an account is suspended are marked `when_suspended`. A new
  permission needs both decided in its migration.
- A society admin cannot let support in. It is the account that agrees, not one society.

## Added in Phase 13

| Permission | Allows | Given to |
|---|---|---|
| `security.emergency.view`, `security.emergency.raise` | See alarms and raise one | Guard, security supervisor, society admin, maintenance manager; resident (own alarms) |
| `security.emergency.answer` | Say that one is coming, see contacts, end an alarm | Guard, security supervisor |
| `security.settings.view` | See the emergency numbers and rules of the gate | The same, and every resident |
| `security.settings.manage` | Change them | Security supervisor, society admin |
| `security.child_alert.manage` | Hear when a child of the household leaves alone | Resident (own household) |
| `security.parcel.claim` | Make a code for a parcel | Resident (own household) |
| `security.material.view` | See passes for things | Guard, security supervisor, society admin, maintenance manager; resident (own household) |
| `security.material.approve` | Allow things to leave | Resident (own household), society admin and maintenance manager (the society's things) |
| `security.material.record` | Record that they leave or come back, and ask | Guard, security supervisor |
| `security.patrol.walk` | Walk a round | Guard, security supervisor |
| `security.patrol.view`, `security.patrol.manage` | See rounds; set up patrols and print codes | Security supervisor, society admin |
| `property.parking.view` | See parking places | Guard, security supervisor, society admin, maintenance manager; resident (own) |
| `property.parking.manage` | Add places and give them to units | Society admin, maintenance manager |

- What a guard does needs an open shift, as before. A guard answers alarms of the whole society, and not only of their gate.
- An alarm belongs to the person who raised it, and not to the household. A child alert, a pass for things and a parcel belong to the household.
- The office may not allow the things of a unit to leave.

## Added in Phase 10

| Permission | Allows | Given to |
|---|---|---|
| `integrations.device.view` | Open the list of devices | Society admin, security supervisor, staff manager |
| `integrations.device.oversee` | See every device, and hear about one that nobody else looks after | Society admin |
| `integrations.device.manage` | Add, change, replace and remove devices | Society admin |
| `integrations.gate_device.watch` | See the devices at the gates, and hear when one is silent | Security supervisor |
| `integrations.attendance_device.watch` | The same for attendance machines | Staff manager |
| `security.barrier.open` | Open a barrier | Security supervisor anywhere; a guard at their gate during a shift |
| `security.card.view`, `security.card.block` | See gate cards, block one | Society admin, security supervisor, resident (own household) |
| `security.card.manage` | Give out gate cards | Society admin |

- **A device has no role.** Its key opens the device gateway and nothing else, and its kind limits what it can send (ADR-0028).
- The supervisor cannot give out cards, because they do not see the register of residents.

## Added in Phase 9

| Permission | Allows | Given to |
|---|---|---|
| `documents.document.view`, `documents.document.download` | Documents of the society. Who may open each one is set on the document | Whoever reads notices: residents, committee, office, accountants, auditor, supervisors, technicians |
| `documents.document.manage` | Add, change and withdraw documents, open older versions and see who opened sensitive ones | Society admin, secretary |
| `documents.retention.manage` | Set how long records are kept | Society admin |
| `communications.message.manage` | Word messages, see what did not arrive and send it again | Society admin, secretary |
| `communications.channel.manage` | Turn SMS and WhatsApp on, which costs money | Society admin |

- **Reports have no permissions of their own.** Each asks for that of the screens with the same data (ADR-0027). A file about money also needs
  `finance.report.export`, or the same for the club.
- "Owners" are verified owners of today, "the committee" is everyone with `society.committee.participate`, and "the office" everyone with
  `documents.document.manage`.

## Added in Phase 14

| Permission | Allows | Given to |
|---|---|---|
| `iam.role.manage` | Make, change and end the society's own roles | Tenant admin, society admin |

- **An own role holds only what its maker holds for the whole society**, and nothing that gives access to others, such as
  `iam.role.assign` or `society.management.manage`. See
  [ADR-0044](../decisions/ADR-0044-own-roles.md).
- Bringing in lists needs what each part needs by hand: `property.unit.manage`, `property.ownership.manage`,
  `property.occupancy.manage` and `resident.profile.manage`, `resident.vehicle.manage`, `finance.invoice.create`.

## Added in Phase 15

| Permission | Allows | Given to |
|---|---|---|
| `finance.payment.report` | Tell the office about a payment for a unit of one's own | Resident (own) |
| `finance.meter.record` | Enter readings of meters | Treasurer, accountant |

- The rest uses what was there: discounts, credit notes and deposits that leave go through `finance.correction.request` and
  `finance.correction.approve`, and so do expenses above the limit. A deposit is taken, and a reported payment confirmed, with
  `finance.payment.record`. Statements of the bank need `finance.bank.reconcile`; recording a payment from one needs
  `finance.payment.record` too.
- UPI address, logo, automatic bills and the charge for moving need `finance.book.manage`.

## Added in Phase 17

| Permission | Allows | Given to |
|---|---|---|
| `amenity.place.view` | See which places can be booked, and when they are free | Resident, committee, society admin, maintenance manager, accountant |
| `amenity.place.manage` | Add places, change hours, prices and rules, close a place for some time | Society admin, maintenance manager |
| `amenity.booking.view` | See who booked | Society admin, secretary, president, treasurer, accountant, maintenance manager; resident (own household) |
| `amenity.booking.create` | Book | Resident (own household); society admin, secretary, maintenance manager for any home |
| `amenity.booking.approve` | Confirm, turn down and cancel bookings | Society admin, secretary, president, maintenance manager |
| `maintenance.ticket.oversee` | Hear about requests that stay late for long | President, secretary, treasurer |

- Nobody confirms a booking of their own home. Deposits stay with `finance.payment.record`, and paying them back with corrections.

## Added in Phase 18

| Permission | Allows | Given to |
|---|---|---|
| `society.group.view` | See the groups | Resident, committee, society admin |
| `society.group.join` | Join a group and leave it | Resident |
| `society.group.manage` | Make groups, choose who looks after them, close them, write to them | Society admin, secretary, president; resident (only a group that they look after) |
| `society.poll.view` | See polls | Resident (those that they can or could answer), committee, society admin |
| `society.poll.answer` | Answer | Resident |
| `society.poll.manage` | Write, open, extend and stop polls, and see the names in one that is not secret | Society admin, secretary, president, treasurer, committee member; resident (only for a group that they look after) |

- Nobody sees who chose what in a secret poll.

## Added in Phase 19

| Permission | Allows | Given to |
|---|---|---|
| `community.pet.view` | See pets: the own ones with their vaccinations and those that others share; the office sees all | Resident, society admin, secretary |
| `community.pet.manage` | Enter, change and remove pets of the own home | Resident |
| `community.advert.view` | See adverts and services | Resident, society admin, secretary, president |
| `community.advert.create` | Write, answer and report adverts, block neighbours, report conversations and group notices | Resident |
| `community.advert.moderate` | Remove adverts or show them again, decide about reported conversations and group notices, recommend services, write the rules and the list of words | Society admin, secretary, president |
| `security.helper.search` | Find helpers who agreed | Resident, society admin, security supervisor, guard |
| `security.helper.rate` | Rate a helper who works or worked in the own home | Resident |
| `security.helper.list` | Record that a helper agrees to be found, or no longer does | Society admin, security supervisor, guard |

- Nobody decides about their own advert. Nobody but the two people reads a conversation, unless one of them reports it. Then the office reads it up to that moment, and nobody reads a report about themselves.

## Added in Phase 22

| Permission | Allows | Given to |
|---|---|---|
| `property.agreement.view` | See rental agreements and open the file | Society admin; resident (as an owner of the unit, or as the main contact of the household that it is about) |
| `property.agreement.manage` | Enter and remove agreements, attach the signed copy | Society admin |

- What is still open when a household leaves needs `property.unit.manage`. It shows totals of the dues, without `finance.invoice.view`.
- Entering a price of a spare part needs `maintenance.part.manage`. The screen shows price and value to those who have it.
- Payments from a file need `finance.payment.record`, and the prefix of bill numbers `finance.book.manage`.

## Phase 23

No new permissions.

- Shops and others need those of the accounts: `finance.invoice.create` to add them and prepare bills, `finance.invoice.approve` for a second person, `finance.payment.record` for payments, `finance.correction.request` to cancel. Residents see none of it.
- Months of a budget need `finance.budget.manage`. Limits and holidays of places need `amenity.place.manage`. Who knows which work needs `maintenance.settings.manage`.
- Waiting for a time needs `amenity.booking.create`, for the own home or as the office for any.
- The code for visitors needs `security.gate.manage`. Whoever scans it has no account and no permission: they can ask, and read the name of the society and the gate.

## Added in Phase 24

| Permission | Allows | Given to |
|---|---|---|
| `amenity.booking.check_in` | See at the gate who is expected at a shared place today, and mark who came | Gate guard, security supervisor, on a shift at that gate |

- In the office, marking who came and ending a pause need `amenity.booking.approve`, the rule itself `amenity.place.manage`. Nobody marks or helps the home that they live in or own.
- Pay of household help needs `resident.helper.manage` and living in that home. No other role opens it.
- A shop and an order need `community.advert.create`; removing a shop `community.advert.moderate`, which shows no orders.
- Fixed deposits need `finance.journal.view` and `finance.journal.create`; above the limit a second person posts with `finance.journal.post`. Payments for one purpose need `finance.payment.record`, bills from a file `finance.invoice.create` and, by somebody else, `finance.invoice.approve`.
- The page with the code of today needs no account: whoever has the link sees it.

## Added in Phase 25

No new permissions.

- Pay in the accounts: whoever approves the pay (`hr.payroll.approve`) causes the first entry. Entering it later or that it was paid out needs `finance.journal.create`, and posting `finance.journal.post` by somebody else. Names and single amounts need `hr.payroll.manage`.
- The store in the accounts needs `finance.book.manage` to switch it, and `finance.journal.create` to enter the value at once. Somebody else posts it.
- Cancelling the bookings of a home together needs `amenity.booking.approve`, as for each single one.

## Added in Phase 26

| Permission | Allows | Given to |
|---|---|---|
| `society.problem.manage` | Read and answer reports about the application, and pass one on to us | Tenant admin, society admin, secretary |

- Reporting a problem and downloading one's own data need no permission: everybody can. Reports that were passed on are seen with `platform.support.view` and answered with `platform.support.request`. They do not say who wrote them.
- First steps need `society.settings.view`, and skipping one `society.settings.manage`.
- Lowering a bill of a shop needs `finance.correction.request`, and `finance.correction.approve` of somebody else. The link for a shop needs `finance.invoice.create`. Whoever has the link needs no account and sees the bills of that shop only.
- Readings from a file need `finance.meter.record`.

## Added in Phase 27

| Permission | Allows | Given to |
|---|---|---|
| `society.letter.view` | See letters | Society admin, secretary, president. Residents their own |
| `society.letter.request` | Ask for a letter for a home | Society admin, secretary. Residents for the home that they own or live in |
| `society.letter.manage` | Write and confirm the wording, issue, decline and cancel | Society admin, secretary |
| `society.handover.view` | See the handing over of every office | Society admin, secretary, president. The two people of one need no permission for it |
| `society.handover.manage` | Start and stop it | Society admin, secretary, president |

- Papers of a general meeting need `society.committee.manage` and `finance.report.view` together. Who came needs the first. Owners of a home read what was shared, and the number of homes.
- Checking a letter needs no account: whoever has the code sees the society, the title, the number, the day and whether it counts.
- The calendar needs no permission of its own. Each kind of entry is shown to who sees it on its own screen.

## Added in Phase 28

| Permission | Allows | Given to |
|---|---|---|
| `security.work.view` | See renovation work | Society admin, secretary, president, maintenance manager, security supervisor. Residents that of their home |
| `security.work.request` | Enter work, change the names, end it | Society admin, secretary. Residents for the home that they own or live in |
| `security.work.manage` | Set the hours, allow, decline, move the last day, stop | Society admin, secretary, maintenance manager |
| `society.task.view` | See all tasks, and do one's own | Society admin, secretary, president, treasurer, committee, accountant, auditor, staff manager, purchasing, maintenance manager, security supervisor |
| `society.task.manage` | Add, change, give to somebody else, drop | Society admin, secretary, president, treasurer |
| `platform.usage.view` | See in numbers how societies get on | Super admin, operations, support |

- At the gate, groups and workers need the same right as other visits, on a shift at that gate.
- The logo needs `society.settings.manage`. Everybody who is signed in to the society sees it.
- Finding needs `property.unit.view` for the whole society, and for each other kind the right to see it there.
