# Personal data

**A lawyer has to confirm this page before the first real customer**, above all the periods, the notices to residents and the contract with societies. Nothing here is legal advice.
All questions in one letter, ready to send: [lawyer.md](../for-experts/lawyer.md).

## Who is responsible

The society decides why and how data of its people is used. We work for it, on its instructions. Under the Digital Personal Data Protection Act that is likely "Data Fiduciary" and "Data Processor"; the
contract has to say so. For our own customers' contacts and invoices we are responsible ourselves.

## What, why, how long

| Data | For | Who sees it | Kept |
|---|---|---|---|
| Name, email, phone of residents | Living together, bills, messages | The office; neighbours only if the person agreed | As long as they live there; after that no period yet |
| Units, ownership with proof | Bills, votes | The office, the owner | No period yet |
| Visitors: name, purpose, vehicle, times | Safety at the gate | The household, guards on shift, supervisor | 1 year, the society can change it |
| Names of a group and of workers; company, kind and days of renovation work | Safety at the gate | The household, the office (work only), guards on shift, supervisor | The names with the visits; the work has no period yet |
| Phone of visitors | Calling them back at the gate | Encrypted. The gate and the household | With the visit |
| Household help | Coming and going | The households, guards | No period yet |
| Alarms: who, where, what happened | Help in danger | The person, guards, supervisor, office | No period yet |
| Emergency contacts | Calling somebody in danger | The person; the office, recorded; a guard who goes to an alarm | As long as the person keeps them |
| **Children who leave alone: name, unit, times** | The parents want to know | The household, 7 days; guards the name only, for one unit | No period yet. We advise 30 days |
| Things that leave, patrols, parking | Safety, order | The household, the office, guards | No period yet |
| Answers in polls, people of groups | Knowing what people want | A secret poll: nobody. Otherwise the office and whoever looks after the group, after the end. The people of a group see each other | No period yet |
| Adverts: words, photos, phone if entered | Buying, selling and helping each other | People of the society; the office sees who reported one | The phone until the advert ends; the rest has no period yet |
| Messages about an advert | Agreeing on it | The two people. The office only if one of them reports it, up to that moment, and recorded | No period yet |
| Whom a resident blocked | Leaving each other alone | Only that resident | Until they undo it or delete the account |
| Reports about messages and notices | Deciding about them | The office, except the person concerned | No period yet |
| Pets, their vaccinations | Finding them again, a reminder | The home and the office; neighbours name, photo and unit if the home shares them | No period yet |
| Helpers who agreed: name, work, free times, average rating | Finding household help | People of the society; the phone only with a separate yes | One year, then they are asked again |
| Wage, days and payments of household help | The home keeps track | The people of that home only | No period yet |
| Small shops and their orders | Selling to neighbours | The shop: people of the society. An order: the two people | No period yet |
| Requests, photos | Repairs | The household, the team | 3 years |
| Bills, payments | Accounts | The owner, the accounts office | 8 years |
| Reports about the application: words, screen, a picture if added | Mending what does not work | The office. We see one without the name if the office passes it on | No period yet |
| Letters: name, home, what the person wrote | Proof for a bank or an authority | The person who asked, the office. Whoever scans the code: the title, number and day, not the name or the home | No period yet |
| Who came to a general meeting, for which home | Minutes | The committee side. Other owners the number only | No period yet |
| Handing over an office: who has which role, a note | Going on without a gap | The two people and who manages it | No period yet |
| Tasks of the office: what, who, by when, notes | Getting things done | The office and the committee | No period yet |
| How often something failed in a society, for each day and kind | Finding faults | Our staff. It does not say who tried | 90 days |
| Staff: contract, attendance, leave, pay | Employment | The person, the staff manager; the treasurer and whoever reads the accounts see sums only | No period yet |
| Bank accounts of vendors | Paying them | Encrypted. The last 4 digits; the proof for whoever approves | No period yet |
| Sign-ins, audit trail | Safety, proof | Administrators, the auditor | 1 year outside the database |

**Not collected at all:** Aadhaar, PAN and other identity numbers of residents, faces and fingerprints, video, photos of visitors, health, religion, where a phone is, also not on patrols.

## The page for the people

`/privacy` tells this table in plain words. **It is a draft** and says so at the top until the day of the lawyer's confirmation is entered in `frontend/apps/web/features/legal/privacy.tsx`. It is in English only until then. Whoever
changes this page here changes that one too.

## Rules in the software

- Agreement is asked for each purpose: calls from the gate, SMS and WhatsApp, the list of neighbours. It can be taken back at any time in the app, and counts at once.
- **Children:** members of a household can be entered without a login or contact. A login for a child would need a parent's agreement in a form that the lawyer names; none is offered.
  A parent can turn on a message for when a child leaves alone. We keep what the child is called and when it left, no age and no picture. **The lawyer has to say whether a tick by the parent is enough**, and whether this counts as following
  a child, which the law restricts. Until then we advise real societies not to use it.
- **Emergency contacts** are people who do not use the app. The resident ticks the SMS after asking them, and can take it back.
- What the office looks for with the search is not stored, and is in no address or log.
- Nothing personal is in emails or messages beyond a title, in metrics, in traces, or in addresses of web pages.
- Of a new password, the first 5 characters of a hash go to the list of stolen passwords. Neither the password nor the person can be found from them.

## When someone asks

| They want | Do |
|---|---|
| To see their data | "Download a copy of your data" under "Your sign-in", after the password: one file, kept with us for an hour. It names no other people and says what is not in it ([ADR-0083](../decisions/ADR-0083-copy-of-my-data.md)). No login? The office looks in Residents and Reports |
| A correction | "Household requests" in the app, or the office |
| To be deleted | They delete the account themselves under "Your sign-in", or the office ends the stay and the login. What goes and what stays: [ADR-0061](../decisions/ADR-0061-deleting-an-account.md). **Deleting the rest waits for the periods from the lawyer** ([ADR-0025](../decisions/ADR-0025-documents.md)) |

## Where data goes

| To | What |
|---|---|
| Hosting company, in India | Everything. Contract for processing data needed |
| Email company | Address, title, link |
| Push services of Google, Mozilla, Apple and Microsoft, to browsers | An encrypted title |
| Google and Apple, to the apps from the stores | The title, the name of the society and which screen it opens. **They can read it.** The notice to residents has to say so |
| SMS and WhatsApp company | None chosen yet |
| `api.pwnedpasswords.com` | The start of a hash, see above |
