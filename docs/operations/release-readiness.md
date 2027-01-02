# Is it ready?

State of 2027-01-02.

**Ready for a pilot rehearsal with invented data. Not yet for real people and real money.** The software does what it should and was tested hard. What is missing cannot be written in code: a hosting
company, an independent security test, an accountant, a lawyer, and two people who get the alerts.

**First of all, a trial with invented people:** two weeks, one small server, you and 3 to 5 others. [How it works](../runbooks/trial.md).

## Before the first real customer

| | Who | Why |
|---|---|---|
| 1. Choose a hosting company in India with a managed PostgreSQL 18, storage with versions and object lock, and email | Owner | Everything below needs it |
| 2. Name two people for alerts, and who leads when something serious happens | Owner | An alert that nobody gets is none |
| 3. Independent security test, and correct what it finds | Owner orders it | Our own review is no proof |
| 4. Accountant answers [the questions about the books](../for-experts/accountant.md) | Owner | Before any real money |
| 5. Lawyer answers [the questions about personal data and contracts](../for-experts/lawyer.md) | Owner | The law |
| 6. Lawyer looks at the messages about children who leave alone. Do not offer them before | Owner | Special rules for data of children |
| 7. Set it up there with room for 1,000 people at once, practise [disaster recovery](../runbooks/disaster-recovery.md) with a clock, and repeat the [load test](load-test.md) | We, with the two people | The numbers here come from one small machine |
| 8. Enter prices and what stands on our invoices | Owner | Those in the seed are invented |
| 9. Try it on real phones and, if there are any, with the real barriers and readers | We, with one gate | Only simulated so far |
| 10. One month with one or two societies: [pilot](../runbooks/pilot.md) | All | Then everyone else |

Before the apps go into the stores: [what the stores ask for](apps.md#what-the-stores-ask-for).

Later: SMS and WhatsApp company, online payment, tax on bills, pay with deductions.

## The checklist

### Functions

| | State | Evidence |
|---|---|---|
| Each module works from beginning to end | Yes | Browser tests of each workspace |
| Menus follow the rights | Yes | `lib/navigation.test.ts`, browser tests |
| Several roles and societies | Yes | `tests/iam_test.go`, `management_test.go` |
| Books of society and club apart | Yes | `TestClubBooksAreApart` |
| No place booked twice | Yes | `tests/club_test.go`, many at once |
| A pass cannot be used twice | Yes | `TestOnePassAtTwoGates` |
| Gate without internet | Yes, in a browser | `TestOfflineGate`, browser test. Not on a real tablet |
| An alarm reaches the guard | Yes, in a browser. Not on a real phone in a pocket | `tests/safety_test.go`, `safety.spec.ts` |
| Apps for Android | Yes, on a simulated phone. **Messages through Google and Apple not tried, iPhone app not compiled** | `app.spec.ts`, `push` unit tests, `TestMessagesInTheApps` |
| Failed messages are seen | Yes | Delivery screen, alert `WorkGaveUp` |
| Reports agree with the records | Yes | `TestReportsAgree`, `migrate check` |
| A whole month of a society with 200 homes, and the books agree at its end | Yes, with invented people | `trial_month_test.go` |

### Security

| | State | Evidence |
|---|---|---|
| Two-step verification for people with power | Yes | `TestRBACMatrix`, `mfa_test.go` |
| Customers apart; rights on each record | Yes | `isolation_test.go`, `schema_test.go` |
| No critical or high fault open | **Ours: yes. Independent: missing** | [Review](../security/review.md) |
| Secrets outside the source | Yes | `gitleaks` in CI |
| Sensitive fields protected | Yes | Encrypted, `TestSecretsStayOutOfTheLog` |
| Audit trail cannot be changed | Yes | `TestAuditCopies` |
| Links to files end | Yes, after a minute | `documents_test.go` |
| Limits on requests | On sign-in, links, codes, invitations, devices, uploads and exports | A general limit for each person and address too ([ADR-0093](../decisions/ADR-0093-too-many-requests.md)). **An attack by many computers has to be stopped by the hosting company** |
| Packages and images checked | Yes | CI |

### Database and accounts

| | State | Evidence |
|---|---|---|
| Migrations from nothing, and back | Yes | CI |
| A backup was put back | Yes | `make test-recovery`, `make test-dedicated` in CI |
| Posted entries stay, and both sides agree | Yes | Triggers, `schema_test.go`, load test |
| No payment counts twice | Yes | Load test: each payment sent three times |
| Bank comparison, closing months | Yes | `finance_test.go` |

### Operations

| | State | Evidence |
|---|---|---|
| Health, numbers, dashboard, alerts | Yes | `make test-monitoring` stops real parts and waits for the email |
| Database, Redis, storage, queue, backups watched | Yes | The same |
| Two people who get the alerts | **Missing** | |
| No secrets in logs | Yes | `TestSecretsStayOutOfTheLog` |
| Runbooks: [incident](../runbooks/incident-response.md), [going back](../runbooks/rollback.md), [disaster](../runbooks/disaster-recovery.md), [alerts](../runbooks/alerts.md) | Yes | |

### Speed and failures

| Aim | Measured | |
|---|---|---|
| 95 of 100 ordinary answers within 500 ms, with 1,000 people | Met in the long run: 132 ms over ten minutes on one small machine, which also ran the test. Later short runs on it, when it was slower, took 413 to 662 ms | [Load test](load-test.md). Repeat with the provider |
| 99 of 100 within 1.5 s | Met: 198 ms | The same |
| No payment recorded twice | None | |
| At most 15 minutes lost in a disaster | A few seconds in the drill, with the log sent every 5 s. In operation every 5 minutes | Repeat with the provider |
| Running again within 4 hours | Seconds for a small database in the drill | Repeat with the provider and real size |
| Works when SMS, email or storage fail | Messages wait and go out later; screens go on | `worker_test.go`, `channels_test.go` |
| 99.9 % available | Not measured | Do not promise it yet |

## Known limits

- No real SMS or WhatsApp company, no online payment, no real device, and messages on phones not tried on real ones.
- An app belongs to one installation. A customer with its own server needs an app of its own, or uses the browser.
- Nothing is deleted at the end of its period until the lawyer has confirmed the periods.
- Pay has no deductions. What was approved goes into the accounts, as an entry that a second person posts. The application pays nobody. Tax that is kept back from vendors is typed in, not worked out. No GST on our own invoices.
- A visit counts as entered even if the barrier did not open. Cheap gate cards can be copied.
- A new `ENCRYPTION_KEY` means that devices and cards have to be connected again.
- Customers' own domains only with an installation of their own. The logo of a society stands on its screens, letters and bills; the colours and the name of the product stay ours.
- Hindi, Kannada and Marathi were not yet read by [native speakers](../for-experts/translators.md). Office screens are in English and Hindi, SMS and WhatsApp in English only. Names that a society wrote
  itself stay as they are, and the tables for bringing in lists are in English or Hindi.
- Bookings of shared places carry no tax. When a household moves out, the office sees the later ones and cancels them together. Those of a club belong to the member and stay.
- The value of the store is worked out with the prices of now. It is off until a society turns it on with its accountant.
- Polls are no legal votes. There are no elections yet; they come with the next phase. Whoever reads the database directly while a secret poll is open, or a backup from that time, could find out who chose what.
- Nobody checks adverts before they appear; reports find what is wrong. The app takes no money for them. The sentence that guards read to helpers was not seen by a lawyer.
- Small shops: the app checks no licence. **The lawyer has to say what a society and we must do when residents sell food.** Pay of household help is a note of the home and no proof.
- Fixed deposits: tax that the bank keeps back is entered by hand. Whether interest has to be booked before it is paid is a question for the accountant. Bills from a file are not in the tax report.
- Shops see their bills through a link without a login: whoever has the link sees them, until it is stopped or 90 days are over. Lowering such a bill does not work out the tax.
- The file with one's own data leaves out files and the audit trail. A backup can hold a file that was deleted after its hour. The lawyer has to say whether the file is enough.
- Letters: **the lawyer has not read our suggested wordings.** They carry no signature. That nothing is unpaid looks at the books of the society and not at those of a club.
- The annual meeting: the application counts the homes that came and does not know the bylaws. Handing over an office changes no access.
- Calendar: a copy in the calendar of the phone does not follow later changes. The app for Android opens the calendar of the phone, not tried on a real one. The iPhone app and older apps have no button for it.
- A group or workers at the gate: a reader does not open for them. A gate without internet does not know who came through another gate. We know no law about hours for noisy work; the society sets them.
- A video meeting takes place in another program. Who took part there is entered by hand.
- The limit on requests stops a program that runs wild, not an attack by many computers.
- The word list is short and mostly English; native speakers have to add to it. The privacy page is a draft that no lawyer has confirmed. Deleting an account leaves the records of the society.
- GST and TDS are off until a tax adviser confirms the rules. The file for Tally was not tried in Tally. Files of real banks were not tried either, only ones that we wrote.
- What MyGate has and we do not: [comparison](../product/mygate-gap-analysis.md).
