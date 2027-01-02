# Threat model

Scope: Phases 1 to 19. Extend it in each phase. "Tested" names where the control is proved.

| Threat | Control | Tested |
|---|---|---|
| Tenant reads another tenant's data | Context validated against memberships; object check in services; row-level security beneath | `tests/isolation_test.go` |
| Society reads a sibling society | Society part of the context and every scope check | `tests/isolation_test.go` |
| Client forges a tenant or society ID | Context lives on the server-side session; IDs in paths are checked against it | `tests/isolation_test.go` |
| Password guessing | Counters per account+address, per account, per address, taken before verification | `tests/auth_test.go` |
| Forged client address to escape throttling or mislead the audit trail | The edge replaces `X-Forwarded-For`; the API believes only its own proxies | `httpx` unit tests, `make smoke` |
| Script injection in the browser | React escaping; a content security policy with a nonce per request; tokens out of reach of scripts | every browser test fails on a policy error |
| Acting on the wrong society after a switch in another tab | All tabs reload when the workspace changes; the name plate shows it on every screen | `sign-in.spec.ts` |
| Account discovery | Same response and same work whether or not the account exists | `tests/auth_test.go` |
| Stolen refresh token | Single use; replay revokes the whole session | `tests/auth_test.go` |
| Stolen database | Argon2id passwords, hashed tokens, AES-GCM encrypted TOTP secrets | `secure` unit tests |
| TOTP replay | A time step is accepted once | `tests/mfa_test.go` |
| Cross-site request forgery | `SameSite` cookies plus Go's cross-origin protection | `tests/auth_test.go` |
| Self-granted privilege | No one can assign a role to themselves, or above their own scope | `tests/iam_test.go` |
| Privileged account without MFA | Roles flagged `requires_mfa` give nothing until the session is MFA-verified | `tests/mfa_test.go` |
| Audit tampering | Append-only trigger, and no update or delete grant | `tests/schema_test.go` |
| Memory exhaustion through hashing | Bounded concurrent hashing | `secure` unit tests |
| Former owner or occupant keeps access | Access is derived from today's dates on every request, not stored | `tests/property_test.go`, `property.spec.ts` |
| Resident reads a neighbour's data | A unit that is not theirs is 404; names only, never contact details, for their own | `tests/property_test.go` |
| History changed to hide or claim ownership | A trigger allows only an end date, a verification and a proof | `tests/property_test.go` |
| False claim of ownership | No access before verification; the proof, each look at it and self-verification are audited | `tests/property_test.go` |
| Leaked link to a document | Private bucket; signed links live one minute | `tests/property_test.go` |
| Harmful upload | Type found from the content, size limit, always downloaded and never shown on our own address | `document` unit tests |
| One person passes a resolution | Whoever asks cannot decide, in the service and in the database | `tests/governance_test.go` |
| Management company keeps access after the contract | Ending the link ends its people's access at once; so does leaving the company | `tests/management_test.go` |
| Neighbours harvest contact details | The directory lists only who agreed, and shows only what they agreed to; consent can be withdrawn at any time | `tests/resident_app_test.go` |
| Copied identity documents | Neither the number nor a copy is asked for or stored | `tests/resident_app_test.go` |
| The office looks through emergency contacts | Each look is audited, and the screen says so before | `tests/resident_app_test.go` |
| Someone moves a person into a unit that is not theirs | Only verified owners and occupants can ask, about that unit, and the office decides | `tests/resident_app_test.go` |
| A message reaches someone who may not read it | The audience is worked out from today's access, and again before each email | `tests/notification_test.go` |
| Personal data on a shared or lost phone | The service worker keeps pages without data; sign-out ends the session. Gate devices: ADR-0015 | `resident.spec.ts` |
| A pass is used again, after its time, or after it was cancelled | Checked under a lock when someone comes in; each refusal is recorded | `tests/gate_test.go` |
| Someone tries codes until one works | Tokens are random; wrong digits are counted per guard and then refused for a while | `tests/gate_test.go` |
| Stolen database opens the gate | Only hashes of codes, the short ones keyed; phone numbers of visitors encrypted | `tests/gate_test.go` |
| A guard acts at another gate, or after work | The role names the gate, and each action needs an open shift there | `tests/gate_test.go`, `gate.spec.ts` |
| A guard collects contact details of residents | The gate never shows them. A number for a call needs consent, a waiting visitor and leaves a trace | `tests/gate_test.go`, `gate.spec.ts` |
| A guard lets someone in and hides it | Events cannot be changed; exceptions need a reason and go to a supervisor who was not involved | `tests/gate_test.go` |
| New residents see the visitors of the people before them | Everything belongs to one household, not to the unit | `tests/gate_test.go` |
| A gate device is stolen | Data of one shift, encrypted with a key the browser never gives out, for four hours; a supervisor withdraws it | `gate.spec.ts`, `tests/gate_test.go` |
| Forged or repeated entries of a device | Signed by a registered device, and tied to a shift; each entry counts once | `tests/gate_test.go` |
| A stranger uses the code at the gate to learn who lives there, or to disturb a home | The answer is always the same and takes the same time; three questions for a home in 15 minutes and limits for each gate and address; no SMS; the guard decides (ADR-0071) | `tests/daily_test.go` |
| A device's clock is set back to keep an old pass alive | The server refuses new data for a wrong clock, corrects the times and flags them | `tests/gate_test.go`, `rules.test.ts` |
| Somebody at home learns that a person called for help | Only the person who raised the alarm sees it; nobody else of the household is told | `tests/safety_test.go` |
| Somebody is made to take an alarm back | "A mistake" ends nothing. A guard looks and ends it | `tests/safety_test.go`, `safety.spec.ts` |
| A guard collects the numbers of emergency contacts | Shown only in an open alarm, after saying that they are going there, which is recorded | `tests/safety_test.go`, `safety.spec.ts` |
| Somebody learns when children are alone | No list of children. Guards see names for one unit; the message on the phone has no name; the household sees seven days | `tests/safety_test.go` |
| A guard follows people through their vehicles | Whole number only, during a shift, and each look is audited | `tests/safety_test.go` |
| Things are stolen with a made-up pass | Only the household can allow its things and only the office those of the society; a pass counts on one day and once | `tests/safety_test.go` |
| Somebody else fetches a parcel | A code that the household makes, kept as a hash, with five attempts | `tests/safety_test.go`, `safety.spec.ts` |
| A guard says they walked and did not | A scan for each point; the supervisor hears of what is missing | `tests/safety_test.go`, `safety.spec.ts` |
| A photo gives away where or when it was taken | Decoded and written again without that data | `document` unit tests, `tests/maintenance_test.go` |
| An image file that attacks the reader | Size and pixels are checked before decoding; only the new file is stored | `document` unit tests |
| Neighbours or other teams read a request | Access follows the household, the team or the person it was given to; anything else does not exist for them | `tests/maintenance_test.go`, `maintenance.spec.ts` |
| Staff notes reach the resident | They are left out by the API, not by the screen | `tests/maintenance_test.go`, `maintenance.spec.ts` |
| A technician confirms their own work | Refused; the resident or someone else confirms | `tests/maintenance_test.go` |
| Deadlines are changed to hide a miss | Settings count for new requests only, and every miss is kept | `tests/maintenance_test.go` |
| Someone changes the books afterwards | Posted entries, sent bills, payments and allocations are final in the database; corrections add to them | `tests/finance_test.go` |
| One person takes money and hides it | Bills, corrections and refunds need someone else, and so do entries above a limit; every step is audited with its amount | `tests/finance_test.go`, `finance.spec.ts` |
| Entries slipped into a finished month | A closed month refuses them, also while it is being closed | `tests/finance_test.go` |
| A payment or bill counts twice | Idempotency keys, one entry for each source, references that count once | `tests/finance_test.go` |
| More money is used or paid back than there is | Checks on the sums that a trigger keeps, tried at the same moment | `tests/finance_test.go` |
| An owner reads the bills of a neighbour, or of the owner before | Access follows the unit owned today and the day it was bought; anything else does not exist for them | `tests/finance_test.go` |
| The books of a club and a society mix | Foreign keys that include the book, and permissions that do not reach a club | `tests/finance_test.go` |
| Two people get the last place, or an event and a booking the same court | A check on the places taken, an exclusion constraint on time, and locks in one order; tried at the same moment | `tests/club_test.go` |
| Staff of a society read the bills of a club, or one club those of another | Permissions stop at the edge of a club unless marked; foreign keys include the club | `tests/club_test.go`, `club.spec.ts` |
| A card is copied, forged, or used after the membership ended | The code is signed and names a version; a new card ends the old one; the answer comes from the membership as it is now, with the name to compare | `club` unit tests, `tests/club_test.go` |
| A member reads the bookings, bills or guests of another | Only people of the same membership and staff of the club; others see that a time is taken, not by whom | `tests/club_test.go` |
| The desk hides money of a club | It can only take payments and pay back what is owed; taking something off a bill or undoing a payment needs the manager or accountant, and is audited with its amount | `tests/club_test.go` |
| Someone buys from a friend, or for themselves | Two steps above a limit, a resolution above the next; whoever asked, ordered or approved before is barred, in the service and in the database | `tests/purchasing_test.go` |
| A large purchase is made to look cheap | What is approved is the exact price of the order, and a bill above what arrived needs a reason | `tests/purchasing_test.go` |
| Staff tell a vendor what the others ask | Prices stay sealed until the time is over; those typed in from paper are marked | `tests/purchasing_test.go` |
| A vendor reads the prices, orders or bills of another | Their own endpoints, checked against the contact's vendor; anything else does not exist for them | `tests/purchasing_test.go`, `purchasing.spec.ts` |
| Payments are redirected with changed bank details | A proof, a second person who types the number again, and no payment until then | `tests/purchasing_test.go`, `purchasing.spec.ts` |
| Someone who left keeps access | Access follows the last day; the day after, other roles and all sessions end | `tests/staff_test.go` |
| Staff read what others earn, or their documents | Own record only; a supervisor sees neither pay nor documents, and the treasurer only sums | `tests/staff_test.go`, `purchasing.spec.ts` |
| Hours are made up | Every entry says who made it, those of others need a reason, and entries are taken out but never changed | `tests/staff_test.go` |
| Someone approves their own leave, pay or hours | Refused for one's own record, whatever the role | `tests/staff_test.go` |
| A text in an export runs as a formula | Neutralised in the file | `accounting` unit tests |
| Full bank account numbers leak | Of money accounts only the last 2 to 4 digits are stored. Those of vendors are encrypted, and only the last 4 are ever shown | `tests/finance_test.go`, `tests/purchasing_test.go` |
| Someone opens a document that is not for them, or shares its link | Readers are checked at each request, anything else does not exist, and a link works for one minute | `tests/documents_test.go`, `library.spec.ts` |
| An upload carries a virus | It opens only after the scanner checked it; without the scanner it stays closed | `tests/documents_test.go`, `document` unit tests |
| Someone reads in a report what the screens hide | One check for the list, the table, the file and the monthly message, repeated by the worker and at the download | `tests/reports_test.go` |
| Messages go to a phone of someone else | Nothing but a code goes there until it was entered; few codes, few attempts, and only their hash is stored | `tests/channels_test.go` |
| Messages show on a device after its person left it | The device ends with the sign-in, and goes to whoever signs in next | `tests/channels_test.go` |
| Somebody at an open phone deletes the account of its owner | It asks for the password, with few attempts, and sends a last email (ADR-0061) | `tests/store_test.go` |
| After deleting an account, somebody still gets in or gets messages | Sessions, codes, roles and devices go in the same step | `tests/store_test.go` |
| Somebody learns who blocked or reported them | A stopped conversation looks the same whoever stopped it, and the office decides without naming anyone (ADR-0062). They may guess | `tests/store_test.go` |
| The office reads private conversations | Only one that a participant reported, up to that moment, and each reading is recorded | `tests/store_test.go` |
| Google or Apple read messages to the apps | They get the title, the name of the society and which screen to open, nothing else. For browsers it is encrypted (ADR-0059) | `push` unit tests |
| A page of somebody else asks the app for the token of the phone, or opens inside it | Only our own address opens inside, and only its pages are heard; `file:`, `intent:` and `javascript:` go nowhere | `address.test.ts`, `bridge.test.ts` |
| Somebody locks a phone that is not the society's, or a guard gets out of the lock | It works only on a phone that was given to the app while empty; the code is stored as a slow hash, with five tries in five minutes (ADR-0060) | Tried on a simulated phone: home button, back button, restart, wrong code |
| A browser names an inner address as its push service | Only the known services are called | `push` unit tests |
| A failing provider repeats a bill or a message | Each delivery is an event of its own, apart from the change that caused it | `tests/channels_test.go` |
| Someone pretends to be a device | A key for each device, made by the device; each message is signed and names its time; all refusals look the same | `tests/devices_test.go` |
| Someone pretends to be the server and opens a barrier | Our messages are signed too, and an order names the device and ends after 15 seconds | `tests/devices_test.go` |
| A stolen or replaced device goes on working | Removing it, or connecting its replacement, ends its key at once | `tests/devices_test.go`, `devices.spec.ts` |
| Someone guesses a code that connects a device | 10 random letters, an hour, one use, 20 attempts in 15 minutes from one address | `tests/devices_test.go` |
| A device floods or crashes the system | Limits on size and number; each reading is a transaction of its own | `tests/devices_test.go` |
| A repeated message opens a barrier or counts a visit twice | IDs for readings and orders, kept in the database | `tests/devices_test.go` |
| A lost card opens the gate | The household, the supervisor or the office blocks it at once; it ends with the stay | `tests/devices_test.go`, `devices.spec.ts` |
| A stolen database gives out card numbers | Only keyed hashes and the last 4 characters | `tests/devices_test.go` |
| Someone opens a barrier and denies it | Each opening names the person or reader, is audited, and cannot be changed | `tests/devices_test.go` |
| Cameras follow where people drive | Only plates of registered vehicles and expected visitors are kept, as long as visits | `tests/devices_test.go` |
| A customer uses parts that they do not pay for | The plan is asked with every permission, on the server and in the worker | `tests/subscription_test.go` |
| A billing mistake or a late payment closes a gate | What the gate needs goes on while an account is suspended | `tests/subscription_test.go`, `tests/devices_test.go` |
| Support staff look into the data of a customer unasked, or longer than agreed | The customer agrees for one person, one society and 24 hours at most; the end is checked at every request | `tests/support_test.go`, `subscription.spec.ts` |
| Support staff change something, or deny that they looked | Anything but reading is refused first; each look is recorded before the answer goes out | `tests/support_test.go` |
| A reseller reads the data of its customers | It sees names, plans, units and invoices only | `tests/subscription_test.go` |
| An invoice to a customer is changed afterwards, or a transfer counted twice | The database refuses both | `tests/subscription_test.go` |
| Someone turns on more parts in a separate installation | Only the login that owns the schema can | `tests/installation_test.go` |
| A backup is stolen, or turns out to be useless | Encrypted with a key that is not in it; each one is opened and counted after it was made | `infrastructure/dedicated/test.sh` |
| One of our staff takes over an account | Two people are needed, neither for themselves, in the service and in the database; the owner of the account hears about it first | `tests/recovery_test.go`, `recovery.spec.ts` |
| Somebody uses a password that was stolen elsewhere | New passwords are compared with a list of stolen ones, of which only the start of a hash leaves us, and with names and words around the person | `tests/auth_test.go`, `breached` unit tests |
| Somebody with the database hides their traces | A daily copy in storage that is locked, each naming the one before; a command compares both | `tests/auditcopy_test.go` |
| Something stops and nobody notices | Alerts to two people, tested by stopping real parts; one message each day that proves the alerts work | `infrastructure/monitoring/test.sh` |
| The database is lost, or damaged by mistake | The log is sent away every 5 minutes; a drill loses one and puts it back twice, on every change | `infrastructure/recovery/drill.sh` |
| One busy customer makes it slow for all | Queries start from one person or unit, limited connections, 30 seconds at most | `backend/tools/loadtest`, `docs/operations/load-test.md` |
| An old picture of a visitor's code is used again | If the home chose it, the code changes each day, and the link itself opens no gate. Whoever gets the link still sees each code (ADR-0074) | `tests/smaller_gaps_test.go` |
| The office or a neighbour reads what a home pays its help | Only who lives there; for all others it does not exist. The log holds no amount (ADR-0075) | `tests/smaller_gaps_test.go` |
| A seller changes the price after the order, or the office looks at what people buy | Prices are kept with the order and compared when it is sent; no endpoint shows orders to the office (ADR-0077) | `tests/smaller_gaps_test.go` |
| Bills from a file slip past the second person | They wait for approval like prepared ones, and a month has only one kind (ADR-0076) | `tests/smaller_money_test.go` |
| Nonsense makes the program fail | Every endpoint is sent values that nobody should send | `tests/garbage_test.go` |
| A list that somebody brings in blocks the server or unpacks to gigabytes | Limits on size, rows, columns and what a workbook unpacks to; formulas are read, never calculated | `intake` unit tests and fuzzing |
| A list overwrites or doubles a register | It only adds, all or nothing, and two at once wait for each other | `tests/intake_test.go` |
| Someone makes a role to get more rights | Only rights that the maker holds at that moment, none about access, checked again by the service and kept apart by row security | `tests/start_test.go` |
| A notice or document for some reaches others | Readers are asked at each request, also for messages; anything else does not exist | `tests/start_test.go`, `start.spec.ts` |
| Later residents read what was about earlier ones | Documents of a unit open only to people whose time there had begun when they were added | `tests/start_test.go` |
| Someone puts their own UPI address on the bills | Two-step verification, only who manages the books, and everyone who decides on corrections is told at once | `tests/money_test.go` |
| An owner claims a payment that never came | A report changes no bill. The office finds the money first; the same number is refused twice | `tests/money_test.go`, `finance.spec.ts` |
| Large discounts or expenses are split or slipped through | The limit counts all that was taken off one bill; above it a second person approves | `tests/money_test.go` |
| Deposits are used up as income | A liability of its own; paying back or keeping needs two people, and never more than was taken | `tests/money_test.go` |
| Two homes get the hall at the same time | The database refuses it, also when both press at once | `tests/places_test.go` |
| Someone books at a price that they made up | The server works it out and refuses any other | `tests/places_test.go` |
| Neighbours learn who celebrates what, or who owes money | They see "taken" only; a pause for late bills names no amount | `tests/places_test.go` |
| Someone confirms their own booking, or waives their own costs | Refused for a home that one lives in or owns | `tests/places_test.go` |
| The office learns who chose what in a secret poll | Answers carry no name and no time; after the end they are shuffled copies without a key; few answers show no result. Whoever reads the database directly could join them while the poll is open (ADR-0055) | `tests/polls_test.go` |
| Someone answers twice, for another home, or after the end | One row for each home or person; checked again in the transaction and in the database | `tests/polls_test.go` |
| The questions change after people have answered | The database refuses it | `tests/polls_test.go` |
| A resident who looks after a group reaches the whole society | The permission holds for their own group only | `tests/polls_test.go` |
| A society's adverts or phone numbers reach outsiders | Only signed-in people of the society; the number is encrypted, a choice for each advert, and deleted at its end | `tests/community_test.go` |
| Someone offers a home that is not theirs | Only the verified owner of the unit can | `tests/community_test.go` |
| Neighbours silence somebody with reports | One report counts for each home; the office decides, and can show it again; it sees who reported, but not an author who works there | `tests/community_test.go` |
| The office reads what neighbours write to each other | No screen and no endpoint for it. A person with direct access to the database could | `tests/community_test.go` |
| A helper is shown without wanting it, or rated by strangers | Recorded agreement for one year, taken back at any time; only homes that registered them, after three days on which the gate saw them; an average from three people, rounded. Somebody patient can still do it (ADR-0058) | `tests/community_test.go` |
| A statement file fools the books | Lines only suggest. A person confirms each, and money going out has to be an entry that is there | `tests/money_test.go` |
| Personal data in the audit trail | Changes to a resident record which fields changed, not their content | `tests/property_test.go` |
| Secrets in logs or queues | Log redaction; queue carries event IDs only; tokens are created at send time | unit and `tests/worker_test.go` |

## Accepted for now

- Whoever brings in a list confirms all its owners at once, without a proof for each. The audit trail names them and how many (ADR-0043).
- Someone in the office who works with the bank account can still confirm money that did not come. The comparison with the bank shows it.
- The translations were not read by native speakers yet. Fixed messages about security are translated too.
- Anyone with a database owner login can alter the audit rows of the last day before anybody notices. Older days have a copy that nobody can change (ADR-0034).
- A targeted attacker can lock one account for 15 minutes by failing often enough from many addresses.
- If the list of stolen passwords does not answer, a new password is checked only against the short list in the program. An alert tells us.
- Two of our staff who act together can take over an account that has a second step, or name an administrator. The person and the administrators hear about it when it is asked (ADR-0033).
- Our check of who somebody is happens by phone and can be fooled. The runbook asks for two independent signs.
- When the connection breaks at the very moment a session is renewed, the person has to sign in again, because the
  renewal token counts once. Handing out a new one for a few seconds would avoid it and weaken that rule.
- The treasurer alone can open the last closed month again. The reason stays in the audit trail.
- A treasurer and an accountant who act together can record what they like. The internal auditor and the comparison with
  the bank are there to notice.
- A club manager can lower a bill and record that money was paid back, alone. The accountant of the club, the reason and the
  audit trail are there to notice.
- An expense can be recorded without an order, by one person and of any size, and its receipt can be missing. It records money that has already left the bank, so it does not wait. Above the
  limit for own entries, the treasurer and the president are told at once, and the screen shows what has no receipt. The owner decides whether such expenses should wait for a second person.
- The treasurer can raise that limit alone. The president is told.
- A purchase can be split into several below a limit. Each still needs another person, and the approver sees who asked.
- Whoever sends the pay of a month for approval cannot approve it. A club manager who only changed a line in it can, if somebody else sent it. The audit trail names both.
- A staff manager who registers somebody as an employee can end the roles which that person has here, except offices. It is recorded.
- Whoever administers a customer account and knows the email address of a person sees the name with which that person signs in elsewhere.
- Before the first two-step verification is set up, the password alone is enough. The person gets an email when it is set up and when the password changes. Administrators should set it up on the first day.
- A guard can send what a colleague recorded without a connection. It is marked for the supervisor, and the audit trail names the sender.
- Whoever types in a quotation from paper knows its price before the others arrive.
- The proof of a bank account shows the full number to whoever may approve it. Each look is audited.
- Someone can check in on their phone without being there. The place is not recorded; the supervisor sees who is here.
- **Nothing is deleted yet.** The log of visitors, incidents, requests with their photos and contact lines, and the accounts have periods, and records of
  staff who left, names of guests, messages, emergency contacts and vehicles of former residents have none. All wait for a lawyer (ADR-0025). The
  contact line is no longer shown once a request has ended.
- **The code of a patrol point can be photographed** and scanned from anywhere (ADR-0039).
- **An alarm needs a connection, a guard on duty and a screen that somebody touched before.** It adds to a call for help and does not replace one (ADR-0037).
- Any adult of a household can say that they are a parent of a child there. All who live there see it and can turn it off.
- An SMS to an emergency contact names the person who raised the alarm. Whoever has that phone reads it.
- **Cheap cards can be copied.** The number is all they send. Encrypted cards and readers for them are advised (ADR-0029).
- Someone with a screwdriver can take the key out of a cheap device. It can then do what that device could, at that gate, until it is removed.
- A new virus that the scanner does not know yet gets through. Files are checked once, when they arrive, and always download as an attachment.
- Whoever has a gate phone and a cable can empty it. The lock keeps guards in the app; it does not protect against theft. The data on it: ADR-0015.
- The title of a message shows on a locked screen, and an SMS on whichever phone has the number. Both hold the title and no more.
- Someone who gives up a phone number without stopping the messages leaves them to whoever gets it next.
- A file of a report leaves our control once it is downloaded. Who downloaded it is on record.
- A society admin can record an owner and verify them alone. Societies with two administrators may want to forbid
  that; it is one flag in `property.verification`.
- The guard's own phone keeps the number of a resident it called, which the resident agreed to (ADR-0014).
- Devices without a connection cannot see each other: a pass for one visit could be used at two gates. A supervisor sees
  it afterwards.
- Whoever takes over a guard's unlocked device during a shift can act as that guard until the shift or sign-in is ended.
- What a technician types stays readable on the phone until it is sent or they sign out (ADR-0016).
- Residents write free text and send photos, which can show or name other people. The form says who sees them.
- Email carries the title of a notice or meeting. Titles should not name people; nothing enforces that.
- Whoever runs the server of a separate installation can read its settings, keys and database. Only our operations staff have a login there.
- A super admin can change prices and record payments alone. The audit trail shows both.
