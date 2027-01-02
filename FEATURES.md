# What CommunityOS can do

Every feature that works today, with its screens. **This file changes together with the product**: a test compares it with the screens and
names what is missing. How other programs talk to the same functions is in [API.md](API.md).

- **Screens** are addresses in the web app, which the phone apps show too. `…` stands for one record, such as one bill. A list opens its records, so only the list is named.
- **For** names who usually uses it. What each role may do exactly: [roles and permissions](docs/architecture/rbac-matrix.md). A society can make roles of its own.
- What has a limit or waits for somebody is said beside it, and [at the end](#what-waits-for-somebody).

State of 2 January 2027. **Not open for real customers yet:** [what is missing](docs/operations/release-readiness.md).

## Signing in and your account

| Feature | What it does | For | Screens |
|---|---|---|---|
| Sign in | Email and password. Leaked and obvious passwords are refused | Everybody | `/login`, `/forgot-password`, `/set-password` |
| Too much at once | Whoever sends far more requests than anybody at a screen waits some seconds. An alarm never waits | Everybody | |
| Two-step verification | A code from an app on the phone, with recovery codes. Required for roles with power | Everybody | `/verify` |
| Your devices | See where you are signed in, and sign a device out | Everybody | `/security` |
| Several societies in one login | Change between societies, clubs and companies. The name plate and its colour show where you are | Everybody | `/workspaces` |
| Help on the screen | “How does this work?” explains 37 of the most important screens in a few sentences. In all four languages for residents, guards and technicians, in English and Hindi for the office | Everybody | At the top of those screens |
| Report a problem | At the end of every screen: a few words and a picture about something in the application that does not work. It goes to the office, and the answer comes back. Name, screen and time go along, what is on the screen does not | Everybody | `/my-reports` |
| A copy of your data | One file with what is stored about the person, after the password. It names nobody else. Without files and the audit trail | Everybody | `/security` |
| Languages | English, Hindi, Kannada and Marathi for residents, guards and technicians. The screens of the office and the accounts are in English and Hindi. No native speaker has read the translations yet | Everybody | `/language` |
| Home | What waits for you. For the office also dues, repairs, staff at work, decisions and the budget. Everybody chooses what stands first and what is left out; an emergency, visitors at the gate and what waits for you always stay | Everybody | `/` |
| Calendar | One month with what concerns you: meetings, your bookings, bills that are due, your shifts, your tasks, the last day to vote, and for the office also contracts, rental agreements and fixed deposits that end. You see nothing that is closed to you elsewhere. One entry at a time can go into the calendar of the phone or computer; it is a copy and does not follow later changes. Not in the iPhone app | Everybody but guards, vendors and staff | `/calendar` |
| Find anything | Beside “Find a screen” (Ctrl K): homes, people, bills by their number, requests and vehicles. It finds only what the person can open anyway, at most eight of each kind. What somebody looked for is not stored | Office | In the menu |
| Your details | Phone number, whom to call in an emergency, and what neighbours may see | Residents | `/my-details` |
| Delete your account | In the app and on a public page, which says what the society keeps | Everybody | `/delete-my-account`, `/delete-account` |
| Privacy and house rules | What is kept and why; how to write to each other. The privacy page is a draft | Everybody | `/privacy`, `/house-rules` |

## Units and people

| Feature | What it does | For | Screens |
|---|---|---|---|
| Buildings and units | Buildings, floors, units, and who owned and who lived there on any day | Office | `/units`, `/units/buildings` |
| Residents | People and organisations, their identity check, and an invitation to the app | Office | `/residents` |
| Household requests | A resident asks to add someone, move out or correct something. The office decides, and sees what the home still owes, its deposit and its bookings before it confirms a move out. It can cancel the later bookings of the home together. It warns and stops nobody | Residents, office | `/requests` |
| Rental agreements | From when to when, with the signed copy. A reminder 60 and 15 days before the end. Only the office, the owner and the main contact of the household see it | Office, owners, tenants | `/rental-agreements`, and on the page of the unit |
| Bring in lists | Units, owners, residents, vehicles, unpaid dues, the bills of a month, payments and meter readings from Excel. All mistakes are shown, and nothing is saved until you say so | Office | `/bring-in` |
| Vehicles | Register them, and find whose vehicle it is | Residents, office | `/vehicles` |
| Parking | Places of units and of visitors. A monthly fee can go on the bill by itself, as a charge under “Monthly bills” | Office | `/parking` |
| Neighbours | Only those who agreed to be listed | Residents | `/neighbours` |
| Pets | With vaccinations and a reminder | Residents | `/pets` |

## Gate and safety

| Feature | What it does | For | Screens |
|---|---|---|---|
| Visitors | Invite with a code or QR code, once or repeatedly, also overnight. A repeated pass can have a new code each day. Answer the gate from the phone | Residents | `/visitors`, `/visits/…` |
| Groups | Up to 50 names on one pass. The guard ticks who came in and who left, together or one after the other, also without internet. A reader does not open for a group | Residents, guards | In the invitation under `/visitors`, and at the gate |
| Renovation work | The home enters the work, its days, the company and the names of the workers. The office allows it or says why not, and can stop it. The guard finds the workers in a list and ticks them, at the hours that the society has set. The home changes the names itself. It ends when the household that asked moves out. Names only, no photos and no identity numbers. The permission letter can be written from it | Residents, office, guards | `/works` |
| Pass of a visitor | The page that a visitor opens from the link, without signing in. With a new code each day, it shows the one of today | Visitors | `/pass`, `/pass/today` |
| Asking at the gate | A visitor scans a printed code and asks the home without an account. The home must agree, and the guard still decides. Nobody learns whether a home exists. No SMS is sent for it. Off until the office makes the code under “Gates” | Visitors | `/ask` |
| The gate | Shifts, scanning, asking the home, several visitors at once, deliveries, visits to the society itself, a second check at the desk of a building, and who came to a booked place | Guards | `/gate` |
| Gate without internet | Checks codes and keeps entries, and sends them when the connection is back | Guards | `/gate/offline` |
| Gates and shifts | Add gates, see who works, prepare or withdraw a device, print the code for visitors | Supervisor, office | `/gates` |
| Gate log | Who came in without an answer of the home, and why | Supervisor | `/gate-log` |
| Not let in | People who must not come in, with a reason and an end | Supervisor | `/blocklist` |
| Household help | Register helpers, see when they come and go, rate them, and find one who agreed to be found | Residents, guards | `/helpers`, `/find-help` |
| Pay of household help | A home notes the wage, the days worked and what it paid, and sees what is due. Days come from the gate and can be corrected. It stays when somebody no longer works there. Only the people of that home see it. No money moves | Residents | `/helper-pay/…` |
| Parcels | Taken in and handed over, with a code if somebody else fetches it | Residents, guards | `/parcels` |
| Things that leave | A pass for furniture and machines | Residents, office, guards | `/material` |
| Emergency | An alarm to the guards on duty, who say who goes. Emergency numbers; children who leave alone; visitors who stay too long. The app does not call the police or an ambulance | Residents, guards | `/safety`, `/emergencies/…` |
| Incidents | What happened, with times and what was done | Guards, supervisor | `/incidents` |
| Patrols | Rounds with QR codes at points, and a message when one is left out | Guards, supervisor | `/patrol`, `/patrols`, `/patrol-rounds/…` |
| Devices | QR and card readers, barriers, plate cameras and attendance machines. Tried with a simulator only | Office | `/devices` |
| Gate cards | Give out and block cards | Office | `/access-cards` |

## Maintenance

| Feature | What it does | For | Screens |
|---|---|---|---|
| Requests | By kind and, if the society wants, in more detail, such as a blocked drain. With photos, a deadline, reopening and a rating. Given by itself to somebody who knows the work and is on duty, or else to whoever has the least work | Residents, office | `/maintenance` |
| Work | A board with a column for each stage. Works without internet | Technicians, supervisors | `/work` |
| Teams | Who works in which team | Maintenance manager | `/teams` |
| Late requests | Reported to four levels, one after the other. Working time, holidays, kinds of requests and their details, and who knows which work | Maintenance manager | `/maintenance-settings` |
| Equipment | Papers, history, costs and meter readings | Maintenance manager | `/equipment` |
| Regular work | Requests that come by themselves each month or year, with a checklist | Maintenance manager | `/plans` |
| Contracts | With a reminder before they end | Maintenance manager | `/contracts` |
| Spare parts | Stock, use, and a warning when little is left. Price, storage place and what the stock is worth. A society can have that value in its accounts each month; it is off at first | Maintenance manager | `/parts` |

## Bills and accounts

| Feature | What it does | For | Screens |
|---|---|---|---|
| Your bills | Bills, receipts, what is owed, a UPI code to scan, and "I have paid this" | Owners | `/my-bills` |
| Monthly bills | By unit, area, parking place or meter, for all homes, some buildings or only homes that are let, with tax for each charge. Prepared by themselves on a day, or brought in from another program; a second person approves | Accountant, treasurer | `/billing`, `/bills` |
| Shops and others | Bills for those who own no home, such as a shop or a mobile tower: amounts of each month, or a single bill. A second person approves. Printed and handed over by the office, or opened with a link. A second person approves when a bill is lowered, by what is still open at most, or cancelled | Accountant, treasurer | `/payers`, `/payers/bills/…`, `/payer-bills/…` |
| Bills of a shop, online | The shop sees and prints its own bills with a link that the office sends. No login, 90 days, can be stopped. Whoever has the link sees them | Shops and others | `/shop-bills` |
| Dues | Who owes what, and since when. Shops and others are counted apart | Accountant, treasurer | `/dues` |
| Meters | Readings of water or gas, typed in or from Excel, charged by use, at one price or in steps that the society enters | Accountant | `/meters` |
| Payments | In parts, with credit that is used by itself, and receipts. Many at once from Excel. Money paid ahead can be kept for one purpose, such as maintenance, and then pays only bills for that. If one arrived in time but was entered late, the app proposes to take the late fee off. **No online payment** | Accountant | `/payments` |
| Payments that owners reported | Compared with the bank before they count | Accountant | `/payment-reports` |
| Deposits | Taken, paid back, or a part kept | Accountant, treasurer | `/deposits` |
| Expenses | With receipt. Above a limit a second person approves | Accountant, treasurer | `/expenses` |
| Budget | For a year, beside what was spent, and month by month. The year is split evenly until you change a month | Treasurer | `/budget` |
| Bank and cash | Read a statement from Excel or CSV, with a suggestion for each line. Comparison with the books | Accountant | `/bank`, `/bank/…/statement`, `/comparisons/…` |
| Fixed deposits | Bank, amount, end and expected interest, with a reminder 30 and 7 days before the end. Interest counts once the bank has paid it. Tax that the bank keeps back is an entry by hand | Accountant, treasurer | `/fixed-deposits` |
| Entries | Double-entry books. What is posted is never changed | Accountant, auditor | `/entries` |
| Corrections | Discounts, credit notes and reversals, with approval | Accountant, treasurer | `/corrections` |
| Statements | Trial balance, income and expenses, balance sheet, closing a month, and a file for Tally, not yet tried in Tally | Treasurer, auditor | `/statements` |
| Settings | Financial year, accounts, late fees, taxes, layout of bills, what stands before their number, UPI address, price of moving. Taxes and late fees are off until rates are entered | Treasurer | `/book-settings` |

## Purchasing

| Feature | What it does | For | Screens |
|---|---|---|---|
| Requests | What is needed and why, then prices from several vendors, sealed until the time is over | Purchasing | `/purchasing/requests` |
| Orders | Approved by one person, two, or a resolution, by amount. Deliveries are recorded | Purchasing, treasurer | `/purchasing/orders` |
| Bills of vendors | Compared with the order and the delivery. Tax that is kept back is typed in | Accountant | `/purchasing/bills` |
| Vendors and contracts | New bank details need a proof and a second person | Purchasing | `/purchasing/vendors`, `/purchasing/contracts`, `/purchasing/settings` |
| Login for vendors | They enter prices, see their orders and send bills | Vendors | `/vendor`, `/vendor/quotations/…`, `/vendor/orders/…` |

## Staff

| Feature | What it does | For | Screens |
|---|---|---|---|
| People | Contract, documents, supervisor, first and last day | Staff manager | `/staff/people`, `/staff/settings` |
| Roster | Shifts | Staff manager, supervisors | `/staff/roster` |
| Attendance | From the phone or a machine. Without face, finger or place | Staff, supervisors | `/staff/attendance` |
| Leave | Asked for, decided, and what is left | Staff, supervisors | `/staff/leave` |
| Pay | A monthly record that a second person approves, and a file. The total goes into the accounts as an entry that somebody else posts, and again when it was paid out. **No legal deductions** | Staff manager, treasurer | `/staff/payroll` |
| My work | Check in and out, shifts, leave and pay of your own | Staff | `/my-work` |

## Shared places and clubs

| Feature | What it does | For | Screens |
|---|---|---|---|
| Shared places | Hall, guest room, court: slots, repeated bookings, prices by time, extras, deposit, terms. On the next bill. Who wants a time that is taken can wait: the first in line gets a message and has 12 hours to book | Residents | `/places` |
| Bookings | Confirm, cancel or lower the costs; close a place for some time or on holidays; one limit for places that are alike. A place can have its visits marked. A home that often cancels late or does not come can be kept from booking for some days: off until the society turns it on, and it costs nothing | Office | `/place-bookings`, `/place-settings` |
| Clubs | Any number, each with its own members, staff and **books of its own** | Residents, club | `/clubs`, `/clubs/…/settings` |
| Memberships | Plans, terms, and a card with a QR code | Club | `/clubs/…/members`, `/club-memberships/…`, `/club-cards` |
| Booking in a club | With guests, a waiting list and rules for cancelling | Members | `/clubs/…/book`, `/clubs/…/facilities/…`, `/bookings/…` |
| Reception | Check a card, check in, take a payment | Club | `/clubs/…/desk` |
| Events and classes | With places and a waiting list | Members, club | `/clubs/…/events`, `/club-events/…` |
| Restaurant and stock | Orders, bills, goods | Club | `/clubs/…/orders`, `/orders/…`, `/clubs/…/stock` |
| Bills and report of a club | | Club | `/clubs/…/bills`, `/club-bills/…`, `/clubs/…/report` |

## Deciding and telling

| Feature | What it does | For | Screens |
|---|---|---|---|
| Committees | Who holds which office, and since when | Committee | `/committees` |
| Meetings | At a place, with a link to a video meeting, or both. Invitation, who came, minutes. The video takes place in another program. For a general meeting one person is noted for each home; the product counts the homes and does not say whether that is enough | Committee, owners | `/meetings` |
| Papers for the annual meeting | Accounts of a year, what the society owns and owes, the budget, the resolutions and the agenda in one document. Whoever manages meetings and can read the accounts puts them together and checks them; then the owners get them to read and print, and they no longer change | Committee, owners | `/meetings/…/papers` |
| Handing over an office | What waits for a decision, contracts that end within 90 days, money in bank and cash, open requests, and who has access. The one who leaves hands over, the one who comes confirms, and both keep the same list. It takes no right away and gives none | Committee, office | `/handovers` |
| Tasks | Who does what by when, also straight from a meeting or a resolution. A reminder the day before and the day after, what is late at the top, notes, and a history. Residents and owners do not see them | Committee, office | `/tasks`, and on meetings and resolutions |
| Resolutions | Approved and published, and not changed afterwards | Committee | `/resolutions` |
| Approvals | What waits for you. Nobody approves what they asked for | Committee, office | `/approvals` |
| Notices | For everybody, or for owners, tenants, buildings or units, and who read them | Office | `/notices` |
| Polls and surveys | Also secret ones. They are no legal vote | Office, residents | `/polls` |
| Groups | Of a building or an interest, with notices and polls of their own | Residents | `/groups` |
| Letters | That nothing is unpaid, proof of residence, permission for work, and letters of your own. Residents ask for their home, the office issues them with a number, and they print them or save them as PDF. The office writes and confirms the wording: our texts are a place to begin and no legal advice. A letter that nothing is unpaid is refused while the home owes something to the society; bills of a club are not counted | Residents, office | `/letters`, `/letters/wording` |
| Check a letter | Whoever scans the code on a letter sees the society, the title, the number, the date and whether it still counts, and not whom it is about or what it says. Without signing in | Banks, authorities and others | `/check-letter` |
| Documents | For everybody, owners, the committee, the office or one unit, with a virus check | Office, residents | `/documents`, `/retention` |

## Neighbours

| Feature | What it does | For | Screens |
|---|---|---|---|
| Buy and sell | Adverts for 30 days, and writing to each other in the app. The app takes no money | Residents | `/adverts`, `/my-adverts`, `/advert-talks/…` |
| Small shops | A neighbour sells food or crafts to others of the same society, who order in the app. The shop accepts or turns down. They pay each other themselves. The office can remove a shop and does not see the orders | Residents | `/shops`, `/shop-orders` |
| Local services | Plumbers and others whom neighbours recommend | Residents | `/services` |
| Homes | To let or for sale, by their owner | Owners | `/homes-on-offer` |
| Keeping order | Word list, blocking a person, reporting. The office decides. The word list is short and mostly English | Residents, office | `/reported-adverts`, `/reported-posts` |

## Messages and reports

| Feature | What it does | For | Screens |
|---|---|---|---|
| Messages | In the app, on the phone and by email. Each person chooses | Everybody | `/messages`, `/emails` |
| SMS and WhatsApp | Only what is urgent, and only for those who agreed. Waits for a company that sends them | Office | `/messages/channels` |
| Wording and delivery | Own words for messages, and what did not arrive. Security messages have a fixed wording | Office | `/messages/wording`, `/messages/delivery` |
| Reports | Dues, collection, expenses, budget, vendor payments, taxes, visitors, maintenance, shared places, attendance and clubs. As a file, and each month by itself | Office, committee | `/reports` |

## Running a society

| Feature | What it does | For | Screens |
|---|---|---|---|
| First steps | What a new society enters, from the homes to the first bills. It ticks itself off and says what is missing. Steps can be skipped, and nothing is blocked | Office | `/setup` |
| Reported problems | What people say does not work in the application. The office answers, or passes it on to us without the name | Office | `/problems` |
| Society | Name, time zone, language, and a logo that stands on the screens, letters and bills. The colours stay the same. An account can have several societies | Administrators | `/societies` |
| People and roles | Invite, give roles, and make roles of your own | Administrators | `/people`, `/roles` |
| Audit trail | Who did what, and when, in plain words. Copied daily to storage where it cannot be changed | Administrators, auditor | `/audit` |
| Management companies | A company works in societies of others, as long as they allow it | Companies | `/companies`, `/managed-societies` |
| Plan and invoices | What the account can use, what it uses and pays. A trial of 30 days | Administrators, resellers | `/plan`, `/plan/customers/…`, `/plan/invoices/…` |
| Support access | Our staff look only after you agree, for 24 hours at most, and change nothing | Administrators | `/support-access` |

## Our own business

| Feature | What it does | For | Screens |
|---|---|---|---|
| Customers | Accounts, trials, suspending. A suspended account can read, and its gate goes on | Our staff | `/accounts` |
| Plans, prices, invoices | Prices for each unit and month; payments are entered by hand. No GST yet | Our staff | `/pricing`, `/invoices` |
| Support | Ask to look into a society | Our staff | `/support` |
| Reports from societies | Problems that an office passed on. We answer the office | Our staff | `/passed-problems` |
| Societies in use | Which society uses what, where people get stuck, which messages did not arrive, and how many problems are open. Numbers of 30 days, without names; fewer than five people are not counted out | Our staff | `/societies-in-use` |
| Account recovery | Two of us let somebody back in | Our staff | `/recovery` |
| Installations | Customers with a server of their own | Our staff | `/installations` |
| Trial | An installation full of invented people, with one command. A strip on each screen says not to enter real ones, and its emails go to one mailbox instead of the world. [How it works](docs/runbooks/trial.md) | Our staff | On every screen of a trial |

## Apps for phones

| Feature | What it does | State |
|---|---|---|
| App for residents and everybody else | The same screens, with messages, camera, printing and links | Android built and tried on a simulated phone. iPhone never built. Not in the stores |
| App for guards | Begins at the gate. A phone of the gate can be locked to it | The same |
| Without a store | The web app can be installed from the browser, with messages | Works |

More: [apps](docs/operations/apps.md).

## What waits for somebody

| What | Waits for |
|---|---|
| Online payment | The owner: not yet |
| Real money in the books | An accountant who confirms how they work: [questions](docs/for-experts/accountant.md) |
| GST, tax kept back from vendors, deductions from pay | Specialists who confirm the rules |
| Deleting old records | A lawyer who confirms how long they are kept: [questions](docs/for-experts/lawyer.md) |
| Privacy page; messages about children | A lawyer |
| SMS and WhatsApp | A company that sends them |
| Hindi, Kannada and Marathi | Native speakers who read them: [what to do](docs/for-experts/translators.md) |
| Real barriers, readers and phones | Somebody who tries them at a gate |
| Elections, suggestions, voting in a meeting | The next phase |

What others have and we do not: [comparison with MyGate](docs/product/mygate-gap-analysis.md).
