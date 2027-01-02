# The API

Every call of the API, by area. **This file is generated** from [backend/api/openapi.yaml](backend/api/openapi.yaml): change that, or
`backend/tools/apidoc/intro.md` for the words up here, and run `make generate`. A test fails while the file is out of date.
What the product does with these calls is in [FEATURES.md](FEATURES.md).

The description in OpenAPI holds everything about each field. Any viewer for OpenAPI 3.1 shows it, for example
`npx @redocly/cli preview-docs backend/api/openapi.yaml`.

## How it works

- Everything is under `/api/v1`. Answers are `{"data": …}`, lists have `meta.next_cursor` for the next page as `?cursor=`.
- **Sign-in** is for browsers and apps of our own: cookies, and requests that come from pages of other sites are refused. There are no keys for programs of others yet.
- **Errors** are `{"error": {"code", "message", "details", "request_id"}}`. `code` stays the same, `message` is for people, `details` names fields.
- `404` also means "exists, but not for you". `409` means that something changed in the meantime: load it again.
- **Sending twice:** money, visits and everything else that must happen once need `Idempotency-Key`, any unique text. The same key with the same content gives the first answer again.
- **Changing** needs the `version` that was read, so that nobody overwrites what somebody else just wrote.
- **Too much at once** is `429` with `TOO_MANY_REQUESTS`, and `Retry-After` says for how many seconds to wait. Alarms are never refused like this.
- Money is a whole number in the smallest unit (`amount_minor`: paise). Days are `2026-04-01`, times have a zone.
- **Devices** speak a protocol of their own under `/device-gateway`: [ADR-0028](docs/decisions/ADR-0028-devices.md).

Within `/api/v1` fields are added and never change their meaning. Something that has to break becomes `/api/v2`, and the old one goes on for a release at least.

## How to read the tables

- **Send** names the fields of the body, and after a `?` those of the address. In brackets: may be left out.
- **Answer** names the schema in OpenAPI. "list" means a list of them. Without an answer there is nothing but the success.
- **Who** is the permission that is needed in the active workspace. [Which role has it](docs/architecture/rbac-matrix.md). The server also
  checks whose record it is: a resident with `finance.invoice.view` gets only their own bills.

## Areas

902 calls.

| Area | What it holds | Calls |
|---|---|---|
| [Sign-in](#sign-in) | Sessions, passwords and two-step verification | 9 |
| [Me](#me) | The signed-in user | 15 |
| [Platform](#platform) | Customer accounts, managed by platform staff | 8 |
| [Billing](#billing) | Plans, prices, and the invoices and payments of customers | 17 |
| [Plan](#plan) | What an account can use, what it uses and what it pays | 8 |
| [Support](#support) | Our own staff looking into a society, after the customer agreed | 17 |
| [Account recovery](#account-recovery) | Letting people back in who lost their second step, or whose account has no administrator | 5 |
| [Installations](#installations) | Customers with an installation of their own | 5 |
| [Societies](#societies) | Societies of a customer account | 24 |
| [Property](#property) | Buildings, units, and who owns and lives in them | 38 |
| [Residents](#residents) | The register of people and organisations | 16 |
| [Uploads](#uploads) | Bringing in what a society has in a table | 7 |
| [Governance](#governance) | Committees, meetings, resolutions, notices and approvals | 45 |
| [Tasks](#tasks) | Who of the office and the committee does what until when | 12 |
| [Letters](#letters) | Letters of the office: wording, wishes of residents, and a check for whoever holds the paper | 13 |
| [Notifications](#notifications) | What the signed-in person is told | 14 |
| [Messages](#messages) | How a society sends messages: wording, channels and delivery | 8 |
| [Documents](#documents) | Documents that a society shares, and how long records are kept | 10 |
| [Reports](#reports) | Reports, files of them, and monthly reminders | 6 |
| [Visitors](#visitors) | Passes, visits and household help | 41 |
| [Gate](#gate) | Gates, guards, parcels, incidents and work without a connection | 56 |
| [Safety](#safety) | Alarms, children who leave alone and things that leave | 18 |
| [Patrols](#patrols) | Patrols of guards, their points and rounds | 14 |
| [Devices](#devices) | Readers, barriers, attendance machines and cards | 16 |
| [Maintenance](#maintenance) | Requests, equipment, regular work and spare parts | 50 |
| [Accounts](#accounts) | Books, entries, bank accounts and reports | 53 |
| [Bills](#bills) | Charges, bills, payments, expenses and corrections | 77 |
| [Shared places](#shared-places) | The hall, the guest room and other places that residents can book | 25 |
| [Polls](#polls) | Polls and surveys. They show opinions and are no legal vote | 9 |
| [Neighbours](#neighbours) | Adverts between neighbours, conversations about them, and pets | 50 |
| [Groups](#groups) | Groups of residents with notices and polls of their own | 12 |
| [Clubs](#clubs) | Clubs with their members, bookings, events, restaurant and bills | 61 |
| [Purchasing](#purchasing) | Vendors, contracts, requests, quotations, orders and bills of vendors | 67 |
| [Vendors](#vendors) | What vendors see and send themselves | 17 |
| [Staff](#staff) | Employees, shifts, attendance, leave and pay | 46 |
| [Access](#access) | Members and roles | 11 |
| [Audit](#audit) | Audit trail | 2 |

## Sign-in

Sessions, passwords and two-step verification.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `POST /auth/login` | Sign in with email and password. Sets the session cookies. If `mfa.enrolled` is true and `mfa.verified` is false, call `verifyMfa` next | email, password | Me | Everybody |
| `POST /auth/logout` | Sign out. Succeeds even without a session |  |  | Everybody |
| `POST /auth/refresh` | Renew the session. A refresh token works once. `409 REFRESH_RACE` means another tab just refreshed; repeat the original request |  |  | Everybody |
| `POST /auth/password/forgot` | Ask for a password reset email. Always answers the same way, whether or not the account exists | email |  | Everybody |
| `POST /auth/password/reset` | Set a password with an emailed link. Also accepts invitation links. Ends every session of the user | token, password |  | Everybody |
| `POST /auth/mfa/enrol` | Start setting up two-step verification. Nothing changes until `verifyMfa` receives a code made with the new secret | password | Enrolment | Everybody who is signed in |
| `POST /auth/mfa/verify` | Enter a verification or recovery code. Renews the session cookies. Returns recovery codes only when it completes an enrolment | code | RecoveryCodes | Signed in, second step not needed yet |
| `GET /auth/sessions` | List your signed-in devices |  | Session list | Everybody who is signed in |
| `DELETE /auth/sessions/{sessionId}` | Sign out one of your devices |  |  | Everybody who is signed in |

## Me

The signed-in user.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /me` | Get your profile, workspace and permissions |  | Me | Signed in, second step not needed yet |
| `PUT /me/language` | Choose the language of your screens and messages | language |  | Signed in, second step not needed yet |
| `GET /me/home` | Show how you arranged your start page |  | StartPage | Everybody who is signed in |
| `PUT /me/home` | Arrange your start page. It counts for the society that you work in now | parts, hidden |  | Everybody who is signed in |
| `GET /me/deletion` | Show whether you can delete your account |  | AccountDeletion | Everybody who is signed in |
| `POST /me/deletion` | Delete your account. It ends every session at once and cannot be undone. What societies keep about a person stays with them | password |  | Everybody who is signed in |
| `GET /me/problems` | List the problems that you reported. In the active workspace, with the answer if there is one. At most the 50 newest |  | MyProblem list | Everybody who is signed in |
| `POST /me/problems` | Report a problem with the application. It goes to the office of the society. From the workspace of an account it goes to those who run the application. At most 20 in 24 hours | page, words | Created | Everybody who is signed in |
| `POST /me/problems/{problemId}/picture` | Add a picture to your report. One picture, before anybody answers | file |  | Everybody who is signed in |
| `POST /me/data` | Get a file with what is stored about you. One page (HTML) that covers all societies. The link works for one minute, and the file is deleted after an hour. At most 5 in 24 hours | password | Download | Everybody who is signed in |
| `GET /me/contexts` | List the workspaces you can enter |  | Context list | Everybody who is signed in |
| `POST /me/contexts/switch` | Enter a workspace | kind, (tenant_id), (society_id) | Me | Everybody who is signed in |
| `GET /me/resident` | Show the caller's own entry on the register |  | MyRecord | `resident.self.view` |
| `PATCH /me/resident` | Change the caller's own phone number. Names, email addresses and ownership are changed by the office | phone, version |  | `resident.self.manage` |
| `PUT /me/resident/sharing` | Choose what neighbours see of the caller. A phone number or email address is only shown for someone who is listed | listed, phone, email, gate_calls |  | `resident.self.manage` |

## Platform

Customer accounts, managed by platform staff.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /platform/tenants` | List customer accounts | ?(cursor), (limit) | TenantListItem list | `platform.tenant.view` |
| `POST /platform/tenants` | Create a customer account and invite its first administrator | code, name, tenant_type, timezone, default_currency, admin_email, admin_name | Tenant | `platform.tenant.manage` |
| `GET /platform/tenants/{tenantId}` | Get a customer account |  | Tenant | `platform.tenant.view` |
| `PATCH /platform/tenants/{tenantId}` | Edit a customer account | name, timezone, version | Tenant | `platform.tenant.manage` |
| `POST /platform/tenants/{tenantId}/suspend` | Suspend a customer account. Members can still read their records but cannot change them | reason | Tenant | `platform.tenant.suspend` |
| `POST /platform/tenants/{tenantId}/activate` | Activate a customer account |  | Tenant | `platform.tenant.suspend` |
| `GET /platform/societies-in-use` | List how much societies use the application. Numbers of the last 30 days, and no names of people | ?(cursor), (limit) | SocietyInUse list | `platform.usage.view` |
| `GET /platform/societies-in-use/{societyId}` | Show which parts a society uses, and where it gets stuck. Numbers of the last 30 days, and no names of people |  | SocietyInUseDetail | `platform.usage.view` |

## Billing

Plans, prices, and the invoices and payments of customers.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /platform/plans` | List the plans with what they include and cost |  | PlanCatalogue | `platform.billing.view` |
| `PUT /platform/plans/{planId}` | Change what a plan includes. Customers get at once what was added. What was taken out they keep until their period ends | name, description, modules, version |  | `platform.plan.manage` |
| `POST /platform/plans/{planId}/prices` | Set what a plan costs. Counts for customers who start or renew from now on. `BILLING_NOT_SET_UP` until the billing settings are filled in | currency, term, unit_minor, minimum_minor |  | `platform.plan.manage` |
| `GET /platform/billing-settings` | Who sends the invoices, and how long customers have |  | BillingSettings | `platform.billing.view` |
| `PUT /platform/billing-settings` | Change the billing settings | seller_name, seller_address, how_to_pay, trial_days, pay_within_days, grace_days, number_prefix, version |  | `platform.plan.manage` |
| `GET /platform/tenants/{tenantId}/subscription` | See what a customer has and can choose |  | Subscription | `platform.billing.view` |
| `PUT /platform/tenants/{tenantId}/subscription` | Choose a plan for a customer who asked for it | plan_id, term, version |  | `platform.billing.manage` |
| `PUT /platform/tenants/{tenantId}/trial` | Set the last day of a trial | ends_on, reason |  | `platform.billing.manage` |
| `GET /platform/tenants/{tenantId}/usage` | See what a customer uses |  | Usage | `platform.billing.view` |
| `GET /platform/tenants/{tenantId}/payments` | List the transfers of a customer | ?(cursor), (limit) | PlatformPayment list | `platform.billing.view` |
| `POST /platform/tenants/{tenantId}/payments` | Enter a transfer that arrived. It pays the oldest invoices first. What is left waits for the next one | amount_minor, received_on, reference | Created | `platform.billing.manage` |
| `POST /platform/payments/{paymentId}/cancel` | Take back a transfer that was entered wrongly. The invoices that it paid are open again | reason |  | `platform.billing.manage` |
| `GET /platform/resellers` | List the resellers |  | Named list | `platform.billing.view` |
| `PUT /platform/tenants/{tenantId}/reseller` | Say through whom a customer came. The reseller gets the invoices from now on | reseller_id |  | `platform.billing.manage` |
| `GET /platform/invoices` | List the invoices to customers | ?(cursor), (limit), (customer_id), (open) | SubscriptionInvoice list | `platform.billing.view` |
| `GET /platform/invoices/{invoiceId}` | See an invoice |  | SubscriptionInvoiceDetail | `platform.billing.view` |
| `POST /platform/invoices/{invoiceId}/cancel` | Cancel an invoice. With `replace`, a new one for the same time asks for the units of today. Otherwise the customer does not have to pay | reason, replace |  | `platform.billing.manage` |

## Plan

What an account can use, what it uses and what it pays.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /tenants/{tenantId}/subscription` | See the plan of the account and what it includes. A customer of a reseller sees no prices |  | Subscription | `tenant.subscription.view` |
| `PUT /tenants/{tenantId}/subscription` | Choose a plan. A larger plan starts at once and is charged for the days that are left. Anything else starts with the next period | plan_id, term, version |  | `tenant.subscription.manage` |
| `GET /tenants/{tenantId}/usage` | See how many units and how much storage the account uses |  | Usage | `tenant.subscription.view` |
| `GET /tenants/{tenantId}/subscription-invoices` | List the invoices of the account | ?(cursor), (limit) | SubscriptionInvoice list | `tenant.subscription.view` |
| `GET /subscription-invoices/{invoiceId}` | See an invoice |  | SubscriptionInvoiceDetail | `tenant.subscription.view` |
| `GET /tenants/{tenantId}/customers` | List the customers of a reseller |  | ResellerCustomer list | `tenant.subscription.view` |
| `GET /tenants/{tenantId}/customers/{customerId}/subscription` | See the plan of a customer |  | Subscription | `tenant.subscription.view` |
| `PUT /tenants/{tenantId}/customers/{customerId}/subscription` | Choose the plan of a customer | plan_id, term, version |  | `tenant.subscription.manage` |

## Support

Our own staff looking into a society, after the customer agreed.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /platform/problems` | List the reports that societies passed on. They do not say who wrote them | ?(open), (cursor), (limit) | PassedProblem list | `platform.support.view` |
| `GET /platform/problems/{problemId}/picture` | Get a link to the picture of a report. Only when the office passed it on |  | Download | `platform.support.view` |
| `POST /platform/problems/{problemId}/answer` | Answer a report. The office reads it. Whoever wrote the report hears from the office | answer |  | `platform.support.request` |
| `GET /platform/support-access` | List the requests to look into societies | ?(cursor), (limit) | SupportAccess list | `platform.support.view` |
| `GET /platform/support-access/{accessId}/looks` | See what was opened |  | SupportLook list | `platform.support.view` |
| `GET /platform/tenants/{tenantId}/societies` | List the names of the societies of a customer |  | Named list | `platform.support.request` |
| `POST /platform/tenants/{tenantId}/support-access` | Ask a customer to let you look into a society. An administrator of the customer has to agree. Then you can read, but not change anything, and each look is recorded | society_id, reason, hours | Created | `platform.support.request` |
| `POST /platform/support-access/{accessId}/end` | End your look, or withdraw your request |  |  | `platform.support.request` |
| `GET /societies/{societyId}/problems` | List the problems with the application that people reported | ?(open), (cursor), (limit) | Problem list | `society.problem.manage` |
| `GET /problems/{problemId}/picture` | Get a link to the picture of a report |  | Download | `society.problem.manage` |
| `POST /problems/{problemId}/close` | Answer a report and close it. Whoever wrote it is told | answer |  | `society.problem.manage` |
| `POST /problems/{problemId}/pass-on` | Pass a report on to those who run the application. Without the name of whoever wrote it | (note), (with_picture) |  | `society.problem.manage` |
| `GET /tenants/{tenantId}/support-access` | List when support asked to look into the account | ?(cursor), (limit) | SupportAccess list | `tenant.support.view` |
| `GET /support-access/{accessId}/looks` | See what support opened |  | SupportLook list | `tenant.support.view` |
| `POST /support-access/{accessId}/approve` | Let support look into a society |  |  | `tenant.support.decide` |
| `POST /support-access/{accessId}/decline` | Decline a request of support |  |  | `tenant.support.decide` |
| `POST /support-access/{accessId}/end` | End a look of support before its time |  |  | `tenant.support.decide` |

## Account recovery

Letting people back in who lost their second step, or whose account has no administrator.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /platform/recoveries` | List the requests to let somebody back in | ?(cursor), (limit) | Recovery list | `platform.recovery.view` |
| `POST /platform/recoveries` | Ask to let somebody back in. For somebody who lost their second step, or an account whose administrators cannot be reached. A colleague has to approve it, and the customer is told at once | kind, email, (name), (tenant_id), reason, identity_check | Created | `platform.recovery.request` |
| `POST /platform/recoveries/{recoveryId}/approve` | Let the person in |  |  | `platform.recovery.approve` |
| `POST /platform/recoveries/{recoveryId}/decline` | Turn the request down |  |  | `platform.recovery.approve` |
| `POST /platform/recoveries/{recoveryId}/withdraw` | Take back your request |  |  | `platform.recovery.request` |

## Installations

Customers with an installation of their own.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /platform/manifest` | See which software runs here |  | Manifest | `platform.installation.view` |
| `GET /platform/installations` | List the installations that customers have to themselves |  | Installation list | `platform.installation.view` |
| `POST /platform/installations` | Add an installation to the list | tenant_id, name, web_address, region, modules, upgrades, keep_backups_days, (note) | Created | `platform.installation.manage` |
| `PATCH /platform/installations/{installationId}` | Change an installation in the list | name, web_address, region, modules, upgrades, keep_backups_days, (note), status, version |  | `platform.installation.manage` |
| `POST /platform/installations/{installationId}/releases` | Enter which release was installed. Copy it from what the installation shows about itself | release, schema_version, installed_on, backup_checked, (note) |  | `platform.installation.manage` |

## Societies

Societies of a customer account.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /tenants/{tenantId}/societies` | List societies | ?(cursor), (limit) | Society list | `tenant.society.view` |
| `POST /tenants/{tenantId}/societies` | Add a society | code, name, jurisdiction_code, timezone, currency | Society | `tenant.society.create` |
| `GET /societies/{societyId}` | Get a society |  | Society | `society.settings.view` |
| `PATCH /societies/{societyId}` | Edit a society | name, (registered_name), (registration_number), timezone, (language), version | Society | `society.settings.manage` |
| `GET /societies/{societyId}/logo` | Get a link to the logo of the society. The link works for one minute |  | Download | Everybody who is signed in |
| `PUT /societies/{societyId}/logo` | Set the logo of the society. It stands on the screens, letters and bills | file |  | `society.settings.manage` |
| `DELETE /societies/{societyId}/logo` | Remove the logo of the society |  |  | `society.settings.manage` |
| `GET /societies/{societyId}/calendar` | List what happens in some days. What the reader may see elsewhere: meetings, their own bookings, bills and shifts, polls, and for the office what ends. At most 45 days | ?from, until | CalendarEntry list | Everybody who is signed in |
| `POST /societies/{societyId}/find` | Find homes, people, bills, requests and vehicles. For those who see all homes. At most eight of each kind, and only what the reader could open. The words are not kept | words | Found list | `property.unit.view` |
| `GET /tenants/{tenantId}` | Show the account that you work in |  | Account | `tenant.society.view` |
| `GET /tenants/{tenantId}/organizations` | List the companies of an account |  | Organization list | `tenant.society.view` |
| `POST /tenants/{tenantId}/organizations` | Add a company | name | Created | `tenant.organization.manage` |
| `PATCH /organizations/{organizationId}` | Change a company | name, status, version |  | `tenant.organization.manage` |
| `PUT /societies/{societyId}/organization` | Say which company of the account runs a society | organization_id, version |  | `tenant.organization.manage` |
| `GET /societies/{societyId}/management-links` | List the management companies let into a society |  | ManagementLink list | `society.settings.view` |
| `POST /societies/{societyId}/management-links` | Ask a management company to work in a society | company_code | Created | `society.management.manage` |
| `POST /management-links/{managementLinkId}/end` | End a management company's access. Works at once and needs no agreement | reason |  | `society.management.manage` |
| `GET /tenants/{tenantId}/management-links` | List the societies of other accounts that let this company in |  | ManagementLink list | `tenant.society.view` |
| `POST /management-links/{managementLinkId}/accept` | Accept a society |  |  | `tenant.management.manage` |
| `POST /management-links/{managementLinkId}/decline` | Decline a society or give it back | reason |  | `tenant.management.manage` |
| `POST /management-links/{managementLinkId}/staff` | Give one of the company's people a role in the society | user_id, role | Created | `tenant.management.manage` |
| `DELETE /management-links/{managementLinkId}/staff/{userId}` | End the access of one of the company's people |  |  | `tenant.management.manage` |
| `GET /societies/{societyId}/setup` | Show the steps for a new society. Each step follows from what was entered. Steps of parts that the society does not have are left out |  | SetupStep list | `society.settings.view` |
| `POST /societies/{societyId}/setup/skip` | Skip a step, or take it up again | code, skipped |  | `society.settings.manage` |

## Property

Buildings, units, and who owns and lives in them.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/buildings` | List buildings |  | Building list | `property.unit.view` |
| `POST /societies/{societyId}/buildings` | Add a building | code, name | Created | `property.unit.manage` |
| `PATCH /buildings/{buildingId}` | Change a building | code, name, version |  | `property.unit.manage` |
| `GET /buildings/{buildingId}/floors` | List the floors of a building |  | Floor list | `property.unit.view` |
| `POST /buildings/{buildingId}/units` | Add units to a building. Adds all of them or none, and any floor that is missing | units | UnitsAdded | `property.unit.manage` |
| `PATCH /floors/{floorId}` | Name a floor | name, version |  | `property.unit.manage` |
| `GET /societies/{societyId}/units` | List units. Ordered by number, so that A-2 comes before A-10. A resident gets only their own units | ?(search), (building_id), (cursor), (limit) | UnitListItem list | `property.unit.view` |
| `GET /units/{unitId}` | Show a unit with today's owners and occupants |  | Unit | `property.unit.view` |
| `PATCH /units/{unitId}` | Change a unit | code, unit_type, floor_number, area_sq_m, status, version |  | `property.unit.manage` |
| `GET /units/{unitId}/ownerships` | List everyone who ever owned a unit. Latest start first. Not for residents |  | Ownership list | `property.unit.view` |
| `POST /units/{unitId}/ownerships` | Add an owner. Opens a request to verify the ownership | resident_id, valid_from, (share_basis_points), (valid_until) | Created | `property.unit.manage` |
| `POST /units/{unitId}/transfer` | Transfer a unit to new owners. Ends every ownership on a day and starts the new ones on it | on, owners | TransferResult | `property.unit.manage` |
| `POST /ownerships/{ownershipId}/end` | End an ownership | valid_until |  | `property.unit.manage` |
| `POST /ownerships/{ownershipId}/verify` | Confirm an ownership. From then on the owner can use the app for this unit |  |  | `property.ownership.verify` |
| `POST /ownerships/{ownershipId}/reject` | Reject an ownership that is wrong. The entry stays readable with the reason, but no longer counts | reason |  | `property.ownership.verify` |
| `GET /ownerships/{ownershipId}/proof` | Get a link to the proof of ownership. The link works for one minute. Every call is audited |  | Download | `property.ownership.verify` |
| `PUT /ownerships/{ownershipId}/proof` | Attach the proof of ownership. Can be replaced until the ownership is confirmed or rejected | file |  | `property.unit.manage` |
| `GET /units/{unitId}/leaving` | See what is still open before a household leaves. Dues, deposits and bookings of the unit. It only informs: nobody is stopped from moving out |  | Leaving | `property.unit.manage` |
| `GET /societies/{societyId}/rental-agreements` | List the homes that are let, with when their agreement ends. Homes without an agreement come first, then those that end soonest |  | RentedHome list | `property.agreement.view` |
| `GET /units/{unitId}/rental-agreements` | List the rental agreements of a unit. Owners get those of their time, and the main contact of a household gets its own |  | RentalAgreement list | `property.agreement.view` |
| `POST /units/{unitId}/rental-agreements` | Enter a rental agreement. For the household that rents the unit now. Office, owner and tenant are reminded 60 and 15 days before it ends | starts_on, ends_on, (note) | Created | `property.agreement.manage` |
| `POST /rental-agreements/{agreementId}/remove` | Take back an agreement that was entered by mistake | reason |  | `property.agreement.manage` |
| `GET /rental-agreements/{agreementId}/file` | Get a link to the agreement. The link works for one minute. Every call is audited |  | Download | `property.agreement.view` |
| `PUT /rental-agreements/{agreementId}/file` | Attach the signed agreement. It stays as it is from then on | file |  | `property.agreement.manage` |
| `GET /units/{unitId}/occupancies` | List everyone who ever lived in a unit. Latest start first. Not for residents |  | Occupancy list | `property.unit.view` |
| `POST /units/{unitId}/occupancies` | Record who moves in | occupancy_type, valid_from, (valid_until), members | Created | `property.unit.manage` |
| `POST /occupancies/{occupancyId}/end` | Record that a household moves out. Ends it for every member too. Their access to the app ends on that day | valid_until |  | `property.unit.manage` |
| `POST /occupancies/{occupancyId}/members` | Add someone to a household | resident_id, relationship, valid_from, (valid_until) | Created | `property.unit.manage` |
| `POST /household-members/{householdMemberId}/end` | Record that one person leaves a household | valid_until |  | `property.unit.manage` |
| `GET /societies/{societyId}/move-requests` | List requests to move in or out or to change a household. Residents get the ones they made | ?(cursor), (limit) | MoveRequestListItem list | `property.move_request.view` |
| `POST /units/{unitId}/move-requests` | Ask the office to change who lives in a unit. An owner announces who moves in. Someone who lives there asks for a person to join or leave. Both can say that the household moves out | kind, planned_on, (occupancy_type), (people), (household_member_id), (note) | Created | `property.move_request.create` |
| `GET /move-requests/{moveRequestId}` | Show a request |  | MoveRequest | `property.move_request.view` |
| `POST /move-requests/{moveRequestId}/approve` | Approve a request and make the change. People without a match are added to the register | matches |  | `property.move_request.decide` |
| `POST /move-requests/{moveRequestId}/reject` | Turn down a request | reason |  | `property.move_request.decide` |
| `POST /move-requests/{moveRequestId}/withdraw` | Take back a request |  |  | `property.move_request.create` |
| `GET /societies/{societyId}/parking-places` | List parking places. Residents get those of their units | ?(search), (cursor), (limit) | ParkingPlace list | `property.parking.view` |
| `POST /societies/{societyId}/parking-places` | Add parking places | labels, for_visitors | AddedPlaces | `property.parking.manage` |
| `PATCH /parking-places/{parkingPlaceId}` | Change a parking place or give it to a unit | label, for_visitors, unit_id, status, version |  | `property.parking.manage` |

## Residents

The register of people and organisations.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/residents` | List people and organisations. Ordered by name | ?(search), (cursor), (limit) | ResidentListItem list | `resident.profile.view` |
| `POST /societies/{societyId}/residents` | Add a person or organisation | kind, display_name, (email), (phone) | Created | `resident.profile.manage` |
| `GET /residents/{residentId}` | Show a person or organisation |  | Resident | `resident.profile.view` |
| `PATCH /residents/{residentId}` | Change a person or organisation | display_name, email, phone, version |  | `resident.profile.manage` |
| `POST /residents/{residentId}/invitation` | Invite a person to the app. Can be repeated until they accept. What they see follows from the units they own or live in |  |  | `resident.profile.manage` |
| `DELETE /residents/{residentId}/login` | Stop a person's access as a resident |  |  | `resident.profile.manage` |
| `POST /residents/{residentId}/identity-checks` | Record that someone saw an identity document. Its number is not asked for, and no copy is kept | document_type | Created | `resident.identity.verify` |
| `GET /residents/{residentId}/emergency-contacts` | List whom to call in an emergency. Oldest first and never more than five. The audit trail records when someone else than the person reads them |  | EmergencyContact list | `resident.emergency_contact.view` |
| `POST /residents/{residentId}/emergency-contacts` | Add an emergency contact | name, phone, (relationship), (tell_by_sms) | Created | `resident.emergency_contact.manage` |
| `PATCH /emergency-contacts/{emergencyContactId}` | Change an emergency contact | name, relationship, phone, version, (tell_by_sms) |  | `resident.emergency_contact.manage` |
| `DELETE /emergency-contacts/{emergencyContactId}` | Remove an emergency contact |  |  | `resident.emergency_contact.manage` |
| `GET /societies/{societyId}/vehicles` | List vehicles. Of people who own or live in a unit today. Residents get their own and those of their household | ?(search), (unit_id), (cursor), (limit) | Vehicle list | `resident.vehicle.view` |
| `POST /societies/{societyId}/vehicles` | Register a vehicle | resident_id, unit_id, kind, (registration), (description) | Created | `resident.vehicle.manage` |
| `DELETE /vehicles/{vehicleId}` | Remove a vehicle |  |  | `resident.vehicle.manage` |
| `GET /societies/{societyId}/directory` | List the neighbours who chose to be listed. Ordered by name | ?(search), (cursor), (limit) | Neighbour list | `resident.directory.view` |
| `POST /societies/{societyId}/residents/invitations` | Invite everyone who has an email address and no login. Invites up to 50 people. Call it again with the person in next until next is null | (after) | invited, skipped, next | `resident.profile.manage` |

## Uploads

Bringing in what a society has in a table.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `POST /societies/{societyId}/uploads/units` | Bring in units from a table. Columns: Building, Unit, Floor, Type, and Area sq m or Area sq ft. Buildings and floors that are not there yet are added | file ?(save) | UploadReport | `property.unit.manage` |
| `POST /societies/{societyId}/uploads/people` | Bring in owners and residents from a table. Columns: Unit, Name, Email, Phone, Owner, Lives here, Relationship, Share %, Since, Company. Also needs the rights to manage units and to check owners | file ?(save), (owners_checked) | UploadReport | `resident.profile.manage` |
| `POST /societies/{societyId}/uploads/vehicles` | Bring in vehicles from a table. Columns: Unit, Registration, Kind, Person, Description. Without a name the vehicle belongs to the main contact of the unit | file ?(save) | UploadReport | `resident.vehicle.manage` |
| `POST /books/{bookId}/uploads/bills` | Bring in the bills of a month. For bills that were made in another program. Columns: Unit, For, Amount, with one row for each line of a bill. “For” is the name of a charge or an account. Prepares the bills of that month, which a second person approves like any other | file ?(save), month, (due_on), (issue_on) | UploadReport | `finance.invoice.create` |
| `POST /books/{bookId}/uploads/dues` | Bring in what units owed before. Columns: Unit, To pay. Prepares one set of bills, which a second person approves like any other | file ?(save), (issue_on) | UploadReport | `finance.invoice.create` |
| `POST /books/{bookId}/uploads/payments` | Bring in many payments at once. Columns: Unit, Amount, Date, and if you like Method, Reference and Payer. Each payment counts at once and goes through the same checks as a typed one. At most 1,000 rows | file ?(save), money_account_id | UploadReport | `finance.payment.record` |
| `POST /meters/{meterId}/uploads/readings` | Bring in what many meters show. Columns: Unit, Reading, and if you like New meter (yes when the meter was changed). The same rules as for typed readings. At most 1,000 rows | file ?(save), read_on | UploadReport | `finance.meter.record` |

## Governance

Committees, meetings, resolutions, notices and approvals.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /approvals` | List what waits for a decision here. Only the kinds of decision that the caller may take in the active society | ?(cursor), (limit) | Approval list | Everybody who is signed in |
| `GET /societies/{societyId}/committees` | List committees |  | CommitteeListItem list | `society.committee.view` |
| `POST /societies/{societyId}/committees` | Create a committee | name, (purpose) | Created | `society.committee.manage` |
| `GET /committees/{committeeId}` | Show a committee with every term |  | Committee | `society.committee.view` |
| `PATCH /committees/{committeeId}` | Change or dissolve a committee | name, purpose, status, version |  | `society.committee.manage` |
| `POST /committees/{committeeId}/members` | Record a term on a committee. Gives no permissions. Roles do that | resident_id, position, valid_from, (valid_until) | Created | `society.committee.manage` |
| `POST /committee-members/{committeeMemberId}/end` | End a term | valid_until |  | `society.committee.manage` |
| `GET /societies/{societyId}/meetings` | List meetings. Committee meetings appear only for those who take part in the committee | ?(cursor), (limit) | MeetingListItem list | `society.committee.view` |
| `POST /societies/{societyId}/meetings` | Schedule a meeting | kind, (committee_id), title, starts_at, (venue), agenda, (video_url) | Created | `society.committee.manage` |
| `GET /meetings/{meetingId}` | Show a meeting |  | Meeting | `society.committee.view` |
| `PATCH /meetings/{meetingId}` | Change a scheduled meeting | title, starts_at, venue, agenda, version, video_url |  | `society.committee.manage` |
| `POST /meetings/{meetingId}/cancel` | Cancel a meeting | reason |  | `society.committee.manage` |
| `POST /meetings/{meetingId}/minutes` | Record or correct the minutes. A correction is a new revision; earlier ones stay | body |  | `society.committee.manage` |
| `GET /meetings/{meetingId}/folder` | Show the papers and the attendance of a general meeting. Owners see what was shared with them, and how many homes came. Tenants see nothing of it |  | MeetingFolder | `society.committee.view` |
| `POST /meetings/{meetingId}/papers` | Put the accounts, a budget and the resolutions together. Needs the right to see the accounts as well. They keep the figures of this moment. Can be repeated until they are shared | year_id, budget_year_id |  | `society.committee.manage` |
| `POST /meetings/{meetingId}/papers/share` | Give the papers to everybody who owns a home. They cannot be changed or taken back afterwards | prepared_at |  | `society.committee.manage` |
| `PUT /meetings/{meetingId}/attendance` | Note who came for a home. A second time for the same home replaces the first. Possible from 12 hours before the start | unit_id, name, came_as |  | `society.committee.manage` |
| `POST /meetings/{meetingId}/attendance/remove` | Take a home off the attendance | unit_id |  | `society.committee.manage` |
| `GET /societies/{societyId}/handovers` | List the offices that are handed over. Those who only take part see their own. At most the 200 newest |  | OfficeHandoverListItem list | Everybody who is signed in |
| `POST /societies/{societyId}/handovers` | Start handing over an office. It gives and ends no rights | office, from, to | Created | `society.handover.manage` |
| `GET /societies/{societyId}/handover-people` | Find people who can hand over or take over. At most 20 who have a login | ?(search) | HandoverPerson list | `society.handover.manage` |
| `GET /handovers/{handoverId}` | Show an office that is handed over |  | OfficeHandover | Everybody who is signed in |
| `POST /handovers/{handoverId}/hand-over` | Hand an office over, with what is open. For the person who leaves, or somebody who manages it in their place, but not the one who takes over | (words) |  | Everybody who is signed in |
| `POST /handovers/{handoverId}/accept` | Confirm that an office was taken over. For the person who takes over | (words) |  | Everybody who is signed in |
| `POST /handovers/{handoverId}/cancel` | Stop handing over an office | reason |  | `society.handover.manage` |
| `GET /societies/{societyId}/resolutions` | List resolutions. Unpublished ones appear only for those who take part in the committee | ?(cursor), (limit) | ResolutionListItem list | `society.committee.view` |
| `POST /societies/{societyId}/resolutions` | Draft a resolution | (meeting_id), title, body | Created | `society.committee.manage` |
| `GET /resolutions/{resolutionId}` | Show a resolution |  | Resolution | `society.committee.view` |
| `PATCH /resolutions/{resolutionId}` | Change a draft | meeting_id, title, body, version |  | `society.committee.manage` |
| `POST /resolutions/{resolutionId}/submit` | Ask for approval |  |  | `society.committee.manage` |
| `POST /resolutions/{resolutionId}/approve` | Approve a resolution. Gives it the next number. `403 SELF_APPROVAL` for the person who asked |  |  | `society.resolution.approve` |
| `POST /resolutions/{resolutionId}/reject` | Send a resolution back to draft | reason |  | `society.resolution.approve` |
| `POST /resolutions/{resolutionId}/publish` | Publish an approved resolution |  |  | `society.committee.manage` |
| `POST /resolutions/{resolutionId}/withdraw` | Withdraw a resolution that is not approved yet |  |  | `society.committee.manage` |
| `GET /societies/{societyId}/notices` | List notices. Drafts, expired and withdrawn notices appear only for those who write or publish them | ?(cursor), (limit) | NoticeListItem list | `society.notice.view` |
| `POST /societies/{societyId}/notices` | Draft a notice | category, title, body, needs_acknowledgement, (urgent), (expires_on), (audience), (building_ids), (unit_ids) | Created | `society.notice.create` |
| `GET /notices/{noticeId}` | Show a notice |  | Notice | `society.notice.view` |
| `PATCH /notices/{noticeId}` | Change a draft notice | category, title, body, needs_acknowledgement, urgent, expires_on, audience, building_ids, unit_ids, version |  | `society.notice.create` |
| `POST /notices/{noticeId}/publish` | Publish a notice to the society |  |  | `society.notice.publish` |
| `POST /notices/{noticeId}/withdraw` | Withdraw a notice | reason |  | `society.notice.publish` |
| `POST /notices/{noticeId}/deliveries/retry` | Send the messages again that failed |  |  | `society.notice.publish` |
| `POST /notices/{noticeId}/read` | Remember that the caller read or acknowledged a notice | acknowledge |  | `society.notice.view` |
| `GET /societies/{societyId}/departments` | List teams and who works in them |  | Department list | `society.department.view` |
| `POST /societies/{societyId}/departments` | Add a team | name, (club_id) | Created | `society.department.manage` |
| `PATCH /departments/{departmentId}` | Rename, close or reopen a team. A team cannot close while kinds of requests or unfinished work go to it | name, status, version |  | `society.department.manage` |

## Tasks

Who of the office and the committee does what until when.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/tasks` | List the open tasks. What is due first stands in front |  | TaskList | `society.task.view` |
| `POST /societies/{societyId}/tasks` | Give somebody a task | title, (details), assignee_id, due_on, (meeting_id), (resolution_id) | Created | `society.task.manage` |
| `GET /societies/{societyId}/closed-tasks` | List tasks that are done or no longer needed | ?(cursor), (limit) | TaskListItem list | `society.task.view` |
| `GET /societies/{societyId}/task-people` | List who can have a task |  | TaskPerson list | `society.task.manage` |
| `GET /meetings/{meetingId}/tasks` | List the tasks from a meeting. Done or not |  | TaskList | `society.task.view` |
| `GET /resolutions/{resolutionId}/tasks` | List the tasks from a resolution. Done or not |  | TaskList | `society.task.view` |
| `GET /tasks/{officeTaskId}` | Show a task |  | Task | `society.task.view` |
| `PATCH /tasks/{officeTaskId}` | Change a task | title, details, assignee_id, due_on, version |  | `society.task.manage` |
| `POST /tasks/{officeTaskId}/notes` | Write about a task. For the person who has it, and for whoever manages tasks | (words) |  | `society.task.view` |
| `POST /tasks/{officeTaskId}/done` | Say that a task is done. For the person who has it, and for whoever manages tasks | (words) |  | `society.task.view` |
| `POST /tasks/{officeTaskId}/drop` | Say that a task is no longer needed | (words) |  | `society.task.manage` |
| `POST /tasks/{officeTaskId}/reopen` | Open a task again | (words) |  | `society.task.manage` |

## Letters

Letters of the office: wording, wishes of residents, and a check for whoever holds the paper.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/letter-templates` | List the letters that there are words for. Residents get those that they can ask for, without the words |  | LetterTemplate list | `society.letter.view` |
| `POST /societies/{societyId}/letter-templates` | Add a wording. It is a draft until somebody confirms it | kind, title, body, may_ask | Created | `society.letter.manage` |
| `PATCH /letter-templates/{letterTemplateId}` | Change a wording. New words have to be confirmed again | title, body, may_ask, version |  | `society.letter.manage` |
| `POST /letter-templates/{letterTemplateId}/confirm` | Confirm a wording for the society | version |  | `society.letter.manage` |
| `POST /letter-templates/{letterTemplateId}/retire` | Take a wording away. Letters that were issued with it stay |  |  | `society.letter.manage` |
| `GET /societies/{societyId}/letters` | List letters. Newest first. Residents see those they asked for themselves | ?(cursor), (limit), (open) | LetterListItem list | `society.letter.view` |
| `POST /units/{unitId}/letters` | Ask for a letter for a home. For your own home, or any home for the office. Only owners can ask for a letter about dues | template_id, (name), (details) | Created | `society.letter.request` |
| `GET /letters/{letterId}` | Show a letter |  | Letter | `society.letter.view` |
| `POST /letters/{letterId}/issue` | Issue a letter with the next number. A letter about dues is refused while the home owes something in the book of the society. The text cannot change afterwards | (body), (valid_until), wording_version |  | `society.letter.manage` |
| `POST /letters/{letterId}/decline` | Decline the wish for a letter | reason |  | `society.letter.manage` |
| `POST /letters/{letterId}/withdraw` | Take back your wish for a letter |  |  | `society.letter.request` |
| `POST /letters/{letterId}/cancel` | Take back a letter that was issued. Whoever checks the paper learns that it is no longer valid | reason |  | `society.letter.manage` |
| `POST /letter-checks` | Check whether a letter is genuine. For whoever has the paper. It does not say what stands in the letter, or about whom | code | CheckedLetter | Everybody |

## Notifications

What the signed-in person is told.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /notifications` | List what the caller was told in the active society | ?(cursor), (limit) | Notification list | Everybody who is signed in |
| `GET /notifications/unread` | Count what the caller has not read |  | Unread | Everybody who is signed in |
| `POST /notifications/read` | Mark everything up to a moment as read | until |  | Everybody who is signed in |
| `POST /notifications/{notificationId}/read` | Mark one as read |  |  | Everybody who is signed in |
| `GET /notification-preferences` | Show which emails the caller wants from the active society |  | NotificationPreferences | Everybody who is signed in |
| `PATCH /notification-preferences` | Choose which emails to get. Notices that ask for confirmation are always emailed. The app shows everything | (notice_emails), (meeting_emails), (approval_emails), (gate_emails), (maintenance_emails), (bill_emails), (club_emails), (purchasing_emails), (staff_emails), (push_urgent_only) |  | Everybody who is signed in |
| `GET /push-device` | Show whether this browser gets messages |  | PushDevice | Everybody who is signed in |
| `PUT /push-device` | Show messages on this device. For all societies of the caller, until they sign out | endpoint, p256dh, auth |  | Everybody who is signed in |
| `DELETE /push-device` | Stop showing messages on this device |  |  | Everybody who is signed in |
| `PUT /push-device/app` | Show messages on this phone, in an app from a store. For all societies of the caller, until they sign out. It replaces what this sign-in had before, and changes nothing if the token is the same | service, token |  | Everybody who is signed in |
| `GET /message-phone` | Show where the caller gets urgent messages of the active society |  | MessagePhone | Everybody who is signed in |
| `PUT /message-phone` | Give a phone number for urgent messages. Sends a code to it. Nothing else goes there until `confirmMessagePhone` | channel, number |  | Everybody who is signed in |
| `DELETE /message-phone` | Stop urgent messages to the phone |  |  | Everybody who is signed in |
| `POST /message-phone/confirm` | Enter the code and agree to urgent messages | code |  | Everybody who is signed in |

## Messages

How a society sends messages: wording, channels and delivery.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/message-templates` | List the messages whose wording the society may change |  | MessageTemplates | `communications.message.manage` |
| `PUT /societies/{societyId}/message-templates/{kind}` | Change the wording of a message | title, (body) |  | `communications.message.manage` |
| `DELETE /societies/{societyId}/message-templates/{kind}` | Go back to the usual wording |  |  | `communications.message.manage` |
| `GET /societies/{societyId}/message-channels` | Show whether the society sends SMS and WhatsApp |  | MessageChannels | `communications.channel.manage` |
| `PUT /societies/{societyId}/message-channels` | Turn SMS and WhatsApp on or off | sms, whatsapp |  | `communications.channel.manage` |
| `GET /societies/{societyId}/deliveries` | Count what was sent in the last 30 days |  | Deliveries | `communications.message.manage` |
| `GET /societies/{societyId}/deliveries/failed` | List what could not be delivered in the last 30 days. It does not say what the message was about beyond its topic | ?(cursor), (limit) | FailedDelivery list | `communications.message.manage` |
| `POST /societies/{societyId}/deliveries/retry` | Send failed messages again | (delivery_id) |  | `communications.message.manage` |

## Documents

Documents that a society shares, and how long records are kept.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/documents` | List the documents that the caller may see. What is for owners, for the committee or for the office shows only to them. Search looks at titles and descriptions | ?(category), (search), (withdrawn), (unit_id), (cursor), (limit) | DocumentListItem list | `documents.document.view` |
| `POST /societies/{societyId}/documents` | Describe a new document. Its file follows with `addDocumentVersion`. Others see the document only after that | title, category, (description), audience, (unit_id), sensitive | Created | `documents.document.manage` |
| `GET /documents/{documentId}` | Show a document |  | Document | `documents.document.view` |
| `PATCH /documents/{documentId}` | Change what is said about a document or who it is for | title, category, description, audience, (unit_id), sensitive, version |  | `documents.document.manage` |
| `POST /documents/{documentId}/versions` | Add a new version of the file. Older versions are kept for those who manage documents. The file opens once it was checked for viruses | file |  | `documents.document.manage` |
| `GET /documents/{documentId}/download-url` | Get a link to the file. The link works for one minute. For a sensitive document this is recorded in the activity log. Older versions are for those who manage documents | ?(version) | Download | `documents.document.download` |
| `POST /documents/{documentId}/withdraw` | Hide a document from those who read | reason |  | `documents.document.manage` |
| `POST /documents/{documentId}/restore` | Show a withdrawn document again |  |  | `documents.document.manage` |
| `GET /societies/{societyId}/retention` | Show how long records are kept. Nothing is deleted yet. The answer counts what is older than its period |  | Retention | `documents.retention.manage` |
| `PUT /societies/{societyId}/retention` | Set how long records are kept | visitor_months, incident_months, maintenance_months, account_months |  | `documents.retention.manage` |

## Reports

Reports, files of them, and monthly reminders.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/reports` | List the reports that the caller may open. Each report asks for the permissions of the records in it, in the society or in the club |  | Reports | Everybody who is signed in |
| `GET /societies/{societyId}/reports/{report}` | Show a report. Each report asks for the permissions of the records in it, in the society or in the club | ?(from), (until), (club_id) | Report | Everybody who is signed in |
| `PUT /societies/{societyId}/report-subscriptions` | Start or stop the monthly message about a report. The message holds a link and nothing of the report | report, (club_id), monthly |  | Everybody who is signed in |
| `GET /societies/{societyId}/report-exports` | List the files that the caller asked for |  | ReportExports | Everybody who is signed in |
| `POST /societies/{societyId}/report-exports` | Have a report written into a file. It needs the permissions of the report and, where that is about money, also the one to export. The worker checks them again | report, (club_id), (from), (until) | Created | Everybody who is signed in |
| `GET /report-exports/{exportId}/download-url` | Get a link to a file of a report. The link works for one minute. This is recorded in the activity log |  | Download | Everybody who is signed in |

## Visitors

Passes, visits and household help.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/works` | List renovation work. Newest first. Residents get that of their home | ?(open), (cursor), (limit) | WorkListItem list | `security.work.view` |
| `POST /units/{unitId}/works` | Ask for renovation work in a home. Names of workers can follow. Nobody comes in before the office has allowed the work and somebody has named the workers | title, (details), (company), first_day, last_day, (workers) | Created | `security.work.request` |
| `GET /works/{workId}` | Show renovation work |  | Work | `security.work.view` |
| `PUT /works/{workId}/workers` | Say who works there. Replaces the names. Somebody who is taken off and is inside can still leave | names |  | `security.work.request` |
| `POST /works/{workId}/withdraw` | Withdraw the question |  |  | `security.work.request` |
| `POST /works/{workId}/end` | Say that the work is finished. Nobody comes in for it any more |  |  | `security.work.request` |
| `POST /works/{workId}/approve` | Allow renovation work. The named workers can come in on the days and in the hours for work. `NO_WORK_HOURS` while the society has set none | (answer) |  | `security.work.manage` |
| `POST /works/{workId}/decline` | Do not allow renovation work. With a reason, which the home reads | (answer) |  | `security.work.manage` |
| `POST /works/{workId}/stop` | Stop work that was allowed | reason |  | `security.work.manage` |
| `PUT /works/{workId}/last-day` | Change the last day | last_day |  | `security.work.manage` |
| `GET /societies/{societyId}/work-hours` | Show the hours for work |  | WorkHoursState | `security.work.view` |
| `PUT /societies/{societyId}/work-hours` | Set the hours for work. They go for the whole society, and for work that was allowed before | from_minute, until_minute, weekdays |  | `security.work.manage` |
| `GET /societies/{societyId}/visitor-passes` | List visitor passes. Residents get those of their household | ?(cursor), (limit) | VisitorPass list | `visitor.pass.view` |
| `POST /units/{unitId}/visitor-passes` | Invite a visitor. The code is in this answer only. Nobody can look it up later | visitor_name, purpose, (party_size), (phone), (registration), single_use, first_day, last_day, (weekdays), from_minute, until_minute, (overnight), (daily_code), (people) | NewGateCode | `visitor.pass.create` |
| `GET /visitor-passes/{passId}` | Show a visitor pass |  | VisitorPassDetail | `visitor.pass.view` |
| `POST /visitor-passes/{passId}/code` | Replace the code of a pass. The old code stops working at once |  | GateCode | `visitor.pass.create` |
| `POST /visitor-passes/{passId}/revoke` | Cancel a pass |  |  | `visitor.pass.create` |
| `GET /societies/{societyId}/visits` | List who came. Residents get the visitors of their household | ?(waiting), (too_long), (cursor), (limit) | VisitListItem list | `visitor.pass.view` |
| `GET /visits/{visitId}` | Show a visit and what happened |  | Visit | `visitor.pass.view` |
| `POST /visits/{visitId}/approve` | Say that a waiting visitor may come in. Someone who answers in place of the household has to give a reason | (reason) |  | `visitor.pass.approve` |
| `POST /visits/{visitId}/deny` | Say that a waiting visitor may not come in | (reason) |  | `visitor.pass.approve` |
| `GET /societies/{societyId}/helpers` | List household help. Residents get those who work for their household | ?(cursor), (limit) | HelperListItem list | `resident.helper.view` |
| `POST /units/{unitId}/helpers` | Register someone who works for a household. A phone number that is known already means the same person | name, kind, (phone) | AddedHelper | `resident.helper.manage` |
| `GET /helpers/{helperId}` | Show a helper and the days they came |  | Helper | `resident.helper.view` |
| `GET /societies/{societyId}/helper-search` | Find household help. Those who agreed to be found, and those who work or worked for a home of the reader. The gate and the office get all. At most 200 | ?(kind), (search) | FoundHelpers | `security.helper.search` |
| `PUT /helpers/{helperId}/rating` | Rate a helper. One rating for each home that the helper works or has worked for. A later one takes its place | unit_id, stars |  | `security.helper.rate` |
| `PUT /helpers/{helperId}/listing` | Record that a helper agrees to be found. Counts for one year | (free_times), shows_phone |  | `security.helper.list` |
| `DELETE /helpers/{helperId}/listing` | No longer show a helper to others |  |  | `security.helper.list` |
| `POST /helpers/{helperId}/code` | Replace the code of a helper. The old code stops working at once |  | GateCode | `resident.helper.manage` |
| `POST /helpers/{helperId}/block` | Keep a helper out | reason |  | `security.blocklist.manage` |
| `POST /helpers/{helperId}/unblock` | Let a helper in again |  |  | `security.blocklist.manage` |
| `POST /day-codes/look` | Show a visitor the code of today. For whoever has the link of a pass with a new code each day | token | DayCode | Everybody |
| `GET /societies/{societyId}/earlier-helpers` | List who worked for your home before. At most the 100 newest. What you noted about their pay stays |  | EarlierHelper list | `resident.helper.manage` |
| `GET /helper-engagements/{engagementId}/pay` | Show what a helper of your home earned in a month. A private record of the home. The office does not see it. Without a month it is the newest one | ?(month) | HelperPay | `resident.helper.manage` |
| `PUT /helper-engagements/{engagementId}/wage` | Enter the wage from a month on | per, amount_minor, first_month |  | `resident.helper.manage` |
| `PUT /helper-engagements/{engagementId}/pay-day` | Correct whether a helper worked on a day | day, worked |  | `resident.helper.manage` |
| `PUT /helper-engagements/{engagementId}/pay-change` | Add to the pay of a month, or take something off | month, amount_minor, (note) |  | `resident.helper.manage` |
| `POST /helper-engagements/{engagementId}/payments` | Note that you paid. No money moves | month, paid_on, amount_minor, (note) | Created | `resident.helper.manage` |
| `DELETE /helper-payments/{helperPaymentId}` | Remove a payment that was noted wrongly |  |  | `resident.helper.manage` |
| `POST /helper-engagements/{engagementId}/end` | Record that a helper no longer works for a household |  |  | `resident.helper.manage` |
| `POST /visits/{visitId}/overnight` | Say that a visitor stays the night |  |  | `visitor.pass.approve` |

## Gate

Gates, guards, parcels, incidents and work without a connection.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /gates/{gateId}/works` | List the work that is allowed today. With the names of the workers and who of them is inside |  | WorkAtGate list | `visitor.entry.record` |
| `GET /societies/{societyId}/gates` | List the gates. Ordered by name |  | Gate list | `security.gate.view` |
| `POST /societies/{societyId}/gates` | Add a gate | name, (building_id) | Created | `security.gate.manage` |
| `PATCH /gates/{gateId}` | Rename, close or reopen a gate | name, status, version, (building_id) |  | `security.gate.manage` |
| `POST /gates/{gateId}/ask-code` | Make a code with which visitors ask a home by themselves. It is shown once, to be printed at the gate. A code that was made before stops working |  | GateAskCode | `security.gate.manage` |
| `DELETE /gates/{gateId}/ask-code` | Turn off the code for visitors |  |  | `security.gate.manage` |
| `POST /gate-asks/look` | Show a visitor where they are | token | GateAskPlace | Everybody |
| `POST /gate-asks` | Ask a home whether you may come in. The answer is always the same, also when there is no such home. The home has to agree, and the guard decides at the gate | token, home, visitor_name, purpose, party_size, (phone), (registration) |  | Everybody |
| `GET /me/shift` | Show the caller's open shift and the gates where they may work |  | MyShift | `visitor.entry.record` |
| `POST /me/shift/end` | End the caller's shift | (handover_note) |  | `visitor.entry.record` |
| `POST /gates/{gateId}/shifts` | Start a shift at a gate. Nothing else can be recorded at a gate without one |  |  | `visitor.entry.record` |
| `GET /societies/{societyId}/shifts` | List shifts | ?(cursor), (limit) | Shift list | `security.shift.view` |
| `POST /shifts/{shiftId}/end` | End the shift of someone who forgot to |  |  | `security.shift.manage` |
| `GET /gates/{gateId}/desk` | Show who is waiting and who is inside. Includes people who came to another gate. Needs a shift at this one |  | Desk | `visitor.event.view` |
| `GET /gates/{gateId}/units` | Find the unit that a visitor wants to go to. At most 20. Shows names and units and nothing else about the people who live here | ?search | GateUnit list | `visitor.entry.record` |
| `POST /gates/{gateId}/checks` | Look up a code without recording an entry. A code that does not let anyone in is refused with `409`, and the attempt is recorded | (token), (code), (pass_id) | CheckedCode | `visitor.entry.record` |
| `POST /gates/{gateId}/walk-ins` | Register someone without a pass and ask the household | unit_id, visitor_name, purpose, (party_size), (phone), (registration) | Created | `visitor.entry.record` |
| `POST /gates/{gateId}/calls` | Get a number to phone the household of a waiting visitor. Only of someone who agreed to it. Every call is recorded. Hand the number to the phone; do not show it | visit_id | GateCall | `visitor.entry.record` |
| `POST /gates/{gateId}/entries` | Let someone in. With a code, or for a visitor whom the household was asked about. Five minutes after asking, the guard may decide with a reason. Two gates that use one pass at once get one success | (token), (code), (visit_id), (party_size), (registration), (reason), (pass_id), (people) | Created | `visitor.entry.record` |
| `POST /gates/{gateId}/overrides` | Let someone in past every check. For emergencies. The supervisors are told and have to review it | visitor_name, (party_size), (registration), (unit_id), reason | Created | `visitor.entry.record` |
| `POST /gates/{gateId}/exits` | Record that someone left. At any gate, whichever one they came in by | (token), (code), (visit_id), (pass_id), (people) |  | `visitor.exit.record` |
| `POST /gates/{gateId}/refusals` | Record that a visitor did not come in | visit_id, (reason) |  | `visitor.entry.record` |
| `GET /societies/{societyId}/gate-events` | List what happened at the gates. Nobody can change or remove these events | ?(to_review), (cursor), (limit) | GateEvent list | `visitor.event.view` |
| `POST /gate-events/{eventId}/review` | Review an exception. Not by the person who caused it | note |  | `security.override.review` |
| `GET /gates/{gateId}/place-bookings` | List the bookings of today at places where the gate marks who comes |  | ExpectedAtPlace list | `amenity.booking.check_in` |
| `POST /gates/{gateId}/place-attendance` | Say whether a home came to its booking. Needs a shift at the gate | booking_id, came |  | `amenity.booking.check_in` |
| `GET /societies/{societyId}/blocklist` | List people and vehicles that are not let in |  | BlocklistEntry list | `security.blocklist.manage` |
| `POST /societies/{societyId}/blocklist` | Stop letting someone in. Needs a phone number or a vehicle | name, (phone), (registration), reason | Created | `security.blocklist.manage` |
| `DELETE /blocklist/{blocklistEntryId}` | Let someone in again |  |  | `security.blocklist.manage` |
| `GET /societies/{societyId}/parcels` | List parcels. Residents get those for their household | ?(cursor), (limit) | Parcel list | `security.parcel.view` |
| `GET /gates/{gateId}/parcels` | List the parcels that wait at a gate | ?(cursor), (limit) | Parcel list | `security.parcel.view` |
| `POST /gates/{gateId}/parcels` | Take in a parcel. The household is told | unit_id, carrier, (description) | Created | `security.parcel.record` |
| `POST /parcels/{parcelId}/hand-over` | Hand over a parcel | to, (code) |  | `security.parcel.record` |
| `POST /parcels/{parcelId}/return` | Give a parcel back to the courier | reason |  | `security.parcel.record` |
| `GET /societies/{societyId}/incidents` | List incidents. Guards and residents get those they reported | ?(cursor), (limit) | IncidentListItem list | `security.incident.view` |
| `POST /societies/{societyId}/incidents` | Report an incident | (gate_id), category, title, description, (urgent) | Created | `security.incident.create` |
| `GET /incidents/{incidentId}` | Show an incident |  | Incident | `security.incident.view` |
| `POST /incidents/{incidentId}/updates` | Add a note to an incident, and close or reopen it | status, note |  | `security.incident.manage` |
| `POST /incidents/{incidentId}/cameras` | Note which camera saw an incident. The pictures stay with the camera system | camera_id, seen_at, (note) |  | `security.incident.manage` |
| `GET /societies/{societyId}/gate-devices` | List the devices that may work without a connection |  | GateDevice list | `security.device.manage` |
| `POST /gates/{gateId}/devices` | Let this device work at a gate without a connection | name, public_key | RegisteredGateDevice | `security.device.manage` |
| `DELETE /gate-devices/{deviceId}` | Withdraw a device. It gets nothing more, and what it still sends is refused |  |  | `security.device.manage` |
| `POST /gate-devices/{deviceId}/bundle` | Get what a device needs for a few hours without a connection. The payload is a signed `OfflineBundleRequest`, and the answer a signed `OfflineBundle` | payload, signature | SignedPayload | `visitor.entry.record` |
| `POST /gate-devices/{deviceId}/sync` | Send what a device recorded without a connection. The payload is a signed `OfflineEvents`. Sending an event again changes nothing. What broke a rule is recorded with a flag for the supervisor | payload, signature | SyncedEvents | `visitor.entry.record` |
| `POST /gates/{gateId}/society-visits` | Let in someone who comes to the society itself. Such as a water tanker. There is no household to ask | visitor_name, purpose, (party_size), (phone), (registration) | Created | `visitor.entry.record` |
| `POST /gates/{gateId}/tower-checks` | Check a visitor at the desk of a building. Records that a visitor who came in at a gate came by | (token), (code), (visit_id), (pass_id), (people) | TowerVisitor | `visitor.entry.record` |
| `POST /gates/{gateId}/vehicle-checks` | Look up whose vehicle this is. Needs the whole number. Every look is recorded | registration | VehicleFound | `visitor.entry.record` |
| `GET /gates/{gateId}/visitor-parking` | List the places for visitors and who stands there |  | ParkingSpot list | `property.parking.view` |
| `POST /gates/{gateId}/visitor-parking` | Give a visitor a place to park | visit_id, parking_place_id |  | `visitor.entry.record` |
| `GET /gates/{gateId}/children` | List children of a unit whose parents want to hear when they leave | ?unit_id | GateChild list | `visitor.exit.record` |
| `POST /gates/{gateId}/child-exits` | Record that a child leaves alone. The household is told. Nothing waits for an answer | child_alert_id |  | `visitor.exit.record` |
| `GET /gates/{gateId}/material-passes` | List things that may leave today, wait for an answer or have to come back |  | MaterialPass list | `security.material.record` |
| `POST /gates/{gateId}/material-passes` | Ask whether things may leave | (unit_id), items, carrier_name, (registration) | Created | `security.material.record` |
| `POST /gates/{gateId}/material-exits` | Record that things leave | material_pass_id |  | `security.material.record` |
| `POST /gates/{gateId}/material-returns` | Record that things are back | material_pass_id |  | `security.material.record` |
| `POST /parcels/{parcelId}/code` | Make a code for a parcel. From then on the parcel is only given to someone who knows it. The code is only told once |  | ParcelCode | `security.parcel.claim` |

## Safety

Alarms, children who leave alone and things that leave.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/safety-settings` | Show the emergency numbers and rules of the gate |  | SafetySettings | `security.settings.view` |
| `PUT /societies/{societyId}/safety-settings` | Set the emergency numbers and rules of the gate | long_stay_hours, numbers |  | `security.settings.manage` |
| `GET /societies/{societyId}/emergencies` | List alarms. Whoever is not in charge gets only their own | ?(open), (cursor), (limit) | EmergencyListItem list | `security.emergency.view` |
| `POST /societies/{societyId}/emergencies` | Raise an alarm. Someone whose alarm is still open gets that one | kind, (unit_id), (place) | Created | `security.emergency.raise` |
| `GET /emergencies/{emergencyId}` | Show an alarm |  | Emergency | `security.emergency.view` |
| `POST /emergencies/{emergencyId}/coming` | Say that you are on the way |  |  | `security.emergency.answer` |
| `POST /emergencies/{emergencyId}/notes` | Add a note to an alarm | note |  | `security.emergency.raise` |
| `POST /emergencies/{emergencyId}/mistake` | Say that the alarm was a mistake. Only for whoever raised it. The alarm stays open until somebody has looked |  |  | `security.emergency.raise` |
| `POST /emergencies/{emergencyId}/close` | End an alarm | note |  | `security.emergency.answer` |
| `GET /units/{unitId}/child-alerts` | List children whose leaving the household hears of. Only for the household |  | ChildAlert list | `security.child_alert.manage` |
| `POST /units/{unitId}/child-alerts` | Hear when a child leaves alone | child_name, is_parent | Created | `security.child_alert.manage` |
| `DELETE /child-alerts/{childAlertId}` | Stop hearing when a child leaves |  |  | `security.child_alert.manage` |
| `GET /societies/{societyId}/material-passes` | List passes for things that leave. Residents get those of their household | ?(cursor), (limit) | MaterialPass list | `security.material.view` |
| `POST /societies/{societyId}/material-passes` | Let things leave. A household for its own things, the office for those of the society | (unit_id), items, carrier_name, (registration), leaves_on, (back_by) | Created | `security.material.approve` |
| `GET /material-passes/{materialPassId}` | Show a pass for things |  | MaterialPassDetail | `security.material.view` |
| `POST /material-passes/{materialPassId}/approve` | Allow things to leave |  |  | `security.material.approve` |
| `POST /material-passes/{materialPassId}/deny` | Refuse that things leave |  |  | `security.material.approve` |
| `POST /material-passes/{materialPassId}/cancel` | Cancel a pass for things |  |  | `security.material.approve` |

## Patrols

Patrols of guards, their points and rounds.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/patrol-routes` | List patrols |  | PatrolRouteItem list | `security.patrol.view` |
| `POST /societies/{societyId}/patrol-routes` | Add a patrol | name, due_minutes | Created | `security.patrol.manage` |
| `GET /patrol-routes/{patrolRouteId}` | Show a patrol with its points |  | PatrolRoute | `security.patrol.view` |
| `PATCH /patrol-routes/{patrolRouteId}` | Change a patrol | name, due_minutes, status, version |  | `security.patrol.manage` |
| `POST /patrol-routes/{patrolRouteId}/points` | Add a point to a patrol. The answer holds the text for the QR code to print. It is only told once | name | PatrolCode | `security.patrol.manage` |
| `POST /patrol-points/{patrolPointId}/code` | Make a new code for a point. The printed one stops working |  | PatrolCode | `security.patrol.manage` |
| `DELETE /patrol-points/{patrolPointId}` | Remove a point from a patrol |  |  | `security.patrol.manage` |
| `GET /societies/{societyId}/patrol-rounds` | List rounds that guards walked | ?(cursor), (limit) | PatrolRoundItem list | `security.patrol.view` |
| `GET /societies/{societyId}/patrol-misses` | List rounds of the last 14 days that nobody walked |  | PatrolMiss list | `security.patrol.view` |
| `GET /patrol-rounds/{patrolRoundId}` | Show a round with its points |  | PatrolRound | `security.patrol.view` |
| `GET /gates/{gateId}/patrols` | Show the patrols and the round of the caller |  | GatePatrols | `security.patrol.walk` |
| `POST /gates/{gateId}/patrols` | Start a round | patrol_route_id | Created | `security.patrol.walk` |
| `POST /gates/{gateId}/patrol-scans` | Record a point of the round | token | PatrolRound | `security.patrol.walk` |
| `POST /gates/{gateId}/patrol-end` | End the round | (note) |  | `security.patrol.walk` |

## Devices

Readers, barriers, attendance machines and cards.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/connected-devices` | List the devices that the caller looks after. The office sees all of them, security those at the gates, and the staff manager attendance machines |  | ConnectedDevice list | `integrations.device.view` |
| `POST /societies/{societyId}/connected-devices` | Add a device. The answer holds the code with which the device connects. It is shown once | kind, (gate_id), name, (place), (direction), (opens_id) | PairingCode | `integrations.device.manage` |
| `GET /connected-devices/{deviceId}` | Get a device |  | ConnectedDevice | `integrations.device.view` |
| `PATCH /connected-devices/{deviceId}` | Change what a device is called and what it does | name, (place), (direction), (opens_id), version |  | `integrations.device.manage` |
| `DELETE /connected-devices/{deviceId}` | Remove a device. Its next message is refused. What it reported stays |  |  | `integrations.device.manage` |
| `POST /connected-devices/{deviceId}/pairing-code` | Make a new code to connect a device. A device that is connected already goes on until the code is used |  | PairingCode | `integrations.device.manage` |
| `GET /connected-devices/{deviceId}/events` | List what a device noticed | ?(cursor), (limit) | DeviceEvent list | `integrations.device.view` |
| `GET /connected-devices/{deviceId}/commands` | List when a barrier was told to open | ?(cursor), (limit) | DeviceCommand list | `integrations.device.view` |
| `POST /connected-devices/{deviceId}/open` | Open a barrier. A guard needs a shift at its gate. A supervisor can do it from anywhere. The answer says that the barrier was asked, and `getGateDevices` whether it opened |  | Created | `security.barrier.open` |
| `GET /gates/{gateId}/connected-devices` | Get the barriers of a gate and what its readers noticed just now. For whoever is on shift there |  | GateDevices | `visitor.event.view` |
| `POST /device-gateway/pair` | Connect a device with its code. For devices, not for people. The device makes its own key, and the code works once | code, public_key, signature | Paired | Everybody |
| `POST /device-gateway/exchange` | Report events and get commands. The only call of a connected device. The payload is a signed `DeviceReport`, and the answer a signed `DeviceReply`. An event that is sent again gets the same answer and has no further effect | device_id, payload, signature | DeviceMessage | A connected device |
| `GET /societies/{societyId}/access-cards` | List the cards that open the gates | ?(cursor), (limit) | AccessCard list | `security.card.view` |
| `GET /units/{unitId}/access-cards` | List the cards of the household of a unit |  | AccessCard list | `security.card.view` |
| `POST /units/{unitId}/access-cards` | Give a card to someone of a household | resident_id, number | Created | `security.card.manage` |
| `POST /access-cards/{cardId}/block` | Block a card for good. The household can do it for its own cards | reason |  | `security.card.block` |

## Maintenance

Requests, equipment, regular work and spare parts.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/maintenance-settings` | Show working hours, holidays and deadlines |  | MaintenanceSettings | `maintenance.settings.manage` |
| `PUT /societies/{societyId}/maintenance-settings` | Set working hours, holidays and deadlines. Requests that are already open keep their deadlines | weekdays, from_minute, until_minute, holidays, policies, auto_assign, version |  | `maintenance.settings.manage` |
| `GET /societies/{societyId}/maintenance-skills` | List who knows which kinds of work |  | WorkerSkills list | `maintenance.settings.manage` |
| `PUT /societies/{societyId}/maintenance-skills` | Set which kinds of work somebody knows. New requests go first to somebody who knows the work and is on duty. A kind of work that nobody is listed for is known by all | user_id, category_ids |  | `maintenance.settings.manage` |
| `GET /societies/{societyId}/ticket-categories` | List the kinds of requests |  | TicketCategory list | `maintenance.category.view` |
| `POST /societies/{societyId}/ticket-categories` | Add a kind of request | name, (department_id) | Created | `maintenance.settings.manage` |
| `PATCH /ticket-categories/{categoryId}` | Change a kind of request. Requests that already came in stay with their team | name, (department_id), status, version |  | `maintenance.settings.manage` |
| `POST /ticket-categories/{categoryId}/subcategories` | Add a detail to a kind of request. Such as blocked drain for plumbing | name | Created | `maintenance.settings.manage` |
| `PATCH /ticket-subcategories/{subcategoryId}` | Change a detail of a kind of request | name, status, version |  | `maintenance.settings.manage` |
| `GET /societies/{societyId}/tickets` | List requests and planned work. Newest first. Residents get those of their household, technicians those that were given to them, and supervisors those of their team | ?(state), (cursor), (limit) | TicketListItem list | `maintenance.ticket.view` |
| `POST /societies/{societyId}/tickets` | Ask for maintenance. Goes to the team for this kind of request | category_id, priority, title, description, (unit_id), (place), (contact), (asset_id), (checklist), (subcategory_id) | Created | `maintenance.ticket.create` |
| `GET /societies/{societyId}/work` | List unfinished work, the most pressing first. At most 200. Of the caller, their teams, or everyone, but not what they asked for themselves |  | TicketListItem list | `maintenance.ticket.view` |
| `GET /tickets/{ticketId}` | Show a request |  | Ticket | `maintenance.ticket.view` |
| `PATCH /tickets/{ticketId}` | Change the kind, priority or equipment of a request. Another kind may take it to another team. A new priority sets new deadlines that still count from when it was asked | (category_id), (priority), (asset_id), (subcategory_id) |  | `maintenance.ticket.assign` |
| `GET /tickets/{ticketId}/workers` | List who can be given a request |  | Worker list | `maintenance.ticket.assign` |
| `POST /tickets/{ticketId}/assign` | Give a request to someone | user_id |  | `maintenance.ticket.assign` |
| `POST /tickets/{ticketId}/start` | Start the work |  |  | `maintenance.ticket.work` |
| `POST /tickets/{ticketId}/complete` | Say what was done. The whole checklist has to be gone through first | text |  | `maintenance.ticket.work` |
| `POST /tickets/{ticketId}/close` | Confirm that it is solved. By the resident who asked, or for other work by someone who did not do it. Without an answer it closes by itself after 3 days | (rating), (text) |  | `maintenance.ticket.close` |
| `POST /tickets/{ticketId}/reopen` | Say that it is not solved. Until 7 days after it was closed | text |  | `maintenance.ticket.close` |
| `POST /tickets/{ticketId}/cancel` | Cancel a request. Residents can until the work starts | text |  | `maintenance.ticket.view` |
| `POST /tickets/{ticketId}/comments` | Write a comment | text, (internal) |  | `maintenance.ticket.view` |
| `GET /tickets/{ticketId}/photos` | Get links to the photos. The links work for one minute |  | TicketPhoto list | `maintenance.ticket.view` |
| `POST /tickets/{ticketId}/photos` | Add a photo. At most 5 by the resident and 5 by the staff. Only the picture is kept, without the place and time in the file | file |  | `maintenance.ticket.view` |
| `POST /tickets/{ticketId}/tasks` | Add a step to the checklist | title | Created | `maintenance.ticket.work` |
| `PATCH /ticket-tasks/{taskId}` | Say how a step went | result, (note) |  | `maintenance.ticket.work` |
| `POST /tickets/{ticketId}/work-logs` | Record time spent | minutes, (note) | Created | `maintenance.ticket.work` |
| `POST /tickets/{ticketId}/parts` | Take parts out of the store for this work, or bring them back | part_id, quantity, (returned) | Created | `maintenance.ticket.work` |
| `GET /societies/{societyId}/assets` | List equipment. Ordered by name. Technicians get what they have unfinished work on | ?(search), (cursor), (limit) | AssetListItem list | `maintenance.asset.view` |
| `POST /societies/{societyId}/assets` | Add equipment | code, name, category_id, (place), (manufacturer), (model), (serial_number), (installed_on) | Created | `maintenance.asset.manage` |
| `GET /assets/{assetId}` | Show equipment. With the last 50 readings |  | Asset | `maintenance.asset.view` |
| `PATCH /assets/{assetId}` | Change equipment | code, name, category_id, (place), (manufacturer), (model), (serial_number), (installed_on), version |  | `maintenance.asset.manage` |
| `POST /assets/{assetId}/retire` | Take equipment out of use. Its record and history stay. Regular work on it is paused | reason |  | `maintenance.asset.manage` |
| `GET /assets/{assetId}/tickets` | List the work on this equipment. Only work that the caller may see | ?(cursor), (limit) | TicketListItem list | `maintenance.asset.view` |
| `POST /assets/{assetId}/readings` | Record what a meter shows. Nobody can change or remove a reading | name, value | Created | `maintenance.reading.record` |
| `POST /assets/{assetId}/documents` | Add a manual or certificate | file |  | `maintenance.asset.manage` |
| `GET /asset-documents/{assetDocumentId}` | Get a link to a document of equipment. The link works for one minute |  | Download | `maintenance.asset.view` |
| `GET /societies/{societyId}/maintenance-plans` | List regular work |  | MaintenancePlan list | `maintenance.asset.view` |
| `POST /societies/{societyId}/maintenance-plans` | Plan regular work. On each of its days it makes planned work with its checklist, unless the work from the time before is unfinished | title, (instructions), category_id, (asset_id), (place), (assignee_id), (checklist), every, unit, first_on, days_to_finish | Created | `maintenance.plan.manage` |
| `PATCH /maintenance-plans/{planId}` | Change, pause or resume regular work | title, (instructions), category_id, (asset_id), (place), (assignee_id), (checklist), every, unit, first_on, days_to_finish, status, version |  | `maintenance.plan.manage` |
| `GET /societies/{societyId}/service-contracts` | List service contracts and warranties |  | ServiceContract list | `maintenance.contract.manage` |
| `POST /societies/{societyId}/service-contracts` | Add a service contract or warranty. Those who manage contracts are told 30 days before it ends | kind, provider, (phone), (reference), starts_on, ends_on, (note), (asset_ids) | Created | `maintenance.contract.manage` |
| `PATCH /service-contracts/{contractId}` | Change a service contract or warranty | kind, provider, (phone), (reference), starts_on, ends_on, (note), (asset_ids), version |  | `maintenance.contract.manage` |
| `GET /societies/{societyId}/spare-parts` | List spare parts |  | SparePart list | `maintenance.part.view` |
| `POST /societies/{societyId}/spare-parts` | Add a spare part | name, unit, (place), (minimum), (price_minor) | Created | `maintenance.part.manage` |
| `PATCH /spare-parts/{partId}` | Change a spare part | name, unit, (place), minimum, status, version, (price_minor) |  | `maintenance.part.manage` |
| `GET /spare-parts/{partId}/movements` | List what came in and went out. Nobody can change or remove these | ?(cursor), (limit) | StockMovement list | `maintenance.part.view` |
| `POST /spare-parts/{partId}/movements` | Take parts into the store, or correct the amount after counting | kind, quantity, (note) | Created | `maintenance.part.manage` |
| `GET /clubs/{clubId}/spare-parts` | List what is in the store of a club |  | SparePart list | `maintenance.part.view` |
| `POST /clubs/{clubId}/spare-parts` | Add something to the store of a club | name, unit, (place), (minimum), (price_minor) | Created | `maintenance.part.manage` |

## Accounts

Books, entries, bank accounts and reports.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/books` | Show the books with their years and months |  | Book list | `finance.report.view`, in a club `club.accounting.view` |
| `POST /societies/{societyId}/books` | Open the books. Comes with a usual list of accounts that can be changed, and the months of the first year | legal_entity, year_starts_on | Created | `finance.book.manage`, in a club `club.accounting.manage` |
| `PATCH /books/{bookId}` | Change the rules of the books. A late fee needs a note of who confirmed that the society may charge it | (payment_details), due_days, own_entry_limit_minor, late_fee_kind, late_fee_value, late_fee_grace_days, (late_fee_basis), legal_entity, version |  | `finance.book.manage`, in a club `club.accounting.manage` |
| `POST /books/{bookId}/years` | Add the next financial year |  |  | `finance.book.manage`, in a club `club.accounting.manage` |
| `POST /periods/{periodId}/close` | Close a month. Nothing can be posted in a closed month. Months close in order |  |  | `finance.book.manage`, in a club `club.accounting.manage` |
| `POST /periods/{periodId}/reopen` | Open a closed month again. The last closed month first | reason |  | `finance.book.manage`, in a club `club.accounting.manage` |
| `GET /books/{bookId}/accounts` | List the accounts with their balances |  | BookAccount list | `finance.report.view`, in a club `club.accounting.view` |
| `POST /books/{bookId}/accounts` | Add an account | code, name, type | Created | `finance.account.manage`, in a club `club.accounting.manage` |
| `PATCH /accounts/{accountId}` | Rename, close or reopen an account | name, status, version |  | `finance.account.manage`, in a club `club.accounting.manage` |
| `GET /accounts/{accountId}/ledger` | Show every posting to an account | ?from, until | Ledger | `finance.report.view`, in a club `club.accounting.view` |
| `GET /books/{bookId}/money-accounts` | List bank accounts and cash |  | MoneyAccount list | `finance.report.view`, in a club `club.accounting.view` |
| `POST /books/{bookId}/money-accounts` | Add a bank account or cash box. Only the last digits of an account number are kept | name, kind, (bank_name), (ending) | Created | `finance.account.manage`, in a club `club.accounting.manage` |
| `PATCH /money-accounts/{moneyAccountId}` | Change a bank account or cash box | name, (bank_name), (ending), status, version |  | `finance.account.manage`, in a club `club.accounting.manage` |
| `GET /books/{bookId}/journals` | List the entries. Newest first | ?(status), (manual), (cursor), (limit) | EntryListItem list | `finance.journal.view`, in a club `club.accounting.view` |
| `POST /books/{bookId}/journals` | Write an entry. It stays a draft until it is posted. Accounts that follow from bills and payments cannot be used | posted_on, narration, lines | Created | `finance.journal.create`, in a club `club.accounting.manage` |
| `GET /journals/{journalId}` | Show an entry |  | Entry | `finance.journal.view`, in a club `club.accounting.view` |
| `PUT /journals/{journalId}` | Change a draft. Only by whoever wrote it | posted_on, narration, lines, version |  | `finance.journal.create`, in a club `club.accounting.manage` |
| `POST /journals/{journalId}/post` | Post a draft. A posted entry never changes. Above the limit of the books, someone else than its author has to post it | version |  | `finance.journal.post`, in a club `club.accounting.manage` |
| `POST /journals/{journalId}/discard` | Discard a draft |  |  | `finance.journal.create`, in a club `club.accounting.manage` |
| `GET /money-accounts/{moneyAccountId}/reconciliations` | List comparisons with bank statements |  | ReconciliationListItem list | `finance.report.view`, in a club `club.accounting.view` |
| `POST /money-accounts/{moneyAccountId}/reconciliations` | Start comparing with a bank statement | ends_on, closing_minor | Created | `finance.bank.reconcile`, in a club `club.accounting.manage` |
| `GET /reconciliations/{reconciliationId}` | Show a comparison with a bank statement |  | Reconciliation | `finance.report.view`, in a club `club.accounting.view` |
| `POST /reconciliations/{reconciliationId}/lines` | Say which postings are on the statement | line_ids, found |  | `finance.bank.reconcile`, in a club `club.accounting.manage` |
| `POST /reconciliations/{reconciliationId}/finish` | Finish a comparison without a difference |  |  | `finance.bank.reconcile`, in a club `club.accounting.manage` |
| `POST /reconciliations/{reconciliationId}/discard` | Discard a comparison |  |  | `finance.bank.reconcile`, in a club `club.accounting.manage` |
| `GET /books/{bookId}/trial-balance` | Show the trial balance | ?(from), until | TrialBalance | `finance.report.view`, in a club `club.accounting.view` |
| `GET /books/{bookId}/profit-and-loss` | Show income and expenses | ?(from), until | ProfitAndLoss | `finance.report.view`, in a club `club.accounting.view` |
| `GET /books/{bookId}/balance-sheet` | Show what the society has and owes on a day | ?until | BalanceSheet | `finance.report.view`, in a club `club.accounting.view` |
| `GET /books/{bookId}/export` | Download all postings of some days as a table. The download is recorded in the activity log | ?from, until | text/csv | `finance.report.export`, in a club `club.accounting.view` |
| `GET /books/{bookId}/fixed-deposits` | List fixed deposits. Those that still run come first, by their last day |  | FixedDepositItem list | `finance.journal.view`, in a club `club.accounting.view` |
| `POST /books/{bookId}/fixed-deposits` | Enter a fixed deposit. Makes the entry in the books. Above the limit of the books it waits until someone else posts it. Without `money_account_id` the money is in the books already and no entry is made | bank, (reference), amount_minor, starts_on, ends_on, expected_interest_minor, (note), (money_account_id), (account_id) | Created | `finance.journal.create`, in a club `club.accounting.manage` |
| `GET /fixed-deposits/{fixedDepositId}` | Show a fixed deposit |  | FixedDeposit | `finance.journal.view`, in a club `club.accounting.view` |
| `POST /fixed-deposits/{fixedDepositId}/interest` | Enter interest that the bank paid. While the deposit goes on | happened_on, amount_minor, money_account_id, (account_id) | Created | `finance.journal.create`, in a club `club.accounting.manage` |
| `POST /fixed-deposits/{fixedDepositId}/end` | Enter that the bank paid the money back. The difference to what was placed is interest. It is below zero when the bank took back interest | happened_on, amount_minor, money_account_id, (account_id) | Created | `finance.journal.create`, in a club `club.accounting.manage` |
| `GET /books/{bookId}/store-value` | Show the value of the store and of the books. For the end of the month that ended last, at the prices of now |  | StoreValue | `finance.journal.view`, in a club `club.accounting.view` |
| `PUT /books/{bookId}/store-value` | Switch on or off that the store goes into the books. While it is on, an entry for the value of the store is proposed after the end of each month. It is off at first | on |  | `finance.book.manage`, in a club `club.accounting.manage` |
| `POST /books/{bookId}/store-value/entry` | Propose the entry for the store now. For the month that ended last. The entry waits until somebody else posts it |  |  | `finance.journal.create`, in a club `club.accounting.manage` |
| `POST /fixed-deposits/{fixedDepositId}/remove` | Take a wrong one off the list. Only for one that was in the books already and has no entries of its own. Undo the entry of any other |  |  | `finance.journal.create`, in a club `club.accounting.manage` |
| `GET /money-accounts/{moneyAccountId}/bank-statements` | List the statements of a bank account |  | BankStatement list | `finance.report.view`, in a club `club.accounting.view` |
| `POST /money-accounts/{moneyAccountId}/bank-statements` | Read a statement from Excel or CSV. Lines that are here already are left out | file | BankStatementRead | `finance.bank.reconcile`, in a club `club.accounting.manage` |
| `DELETE /bank-statements/{bankStatementId}` | Remove a statement. Only while nobody has dealt with one of its lines |  |  | `finance.bank.reconcile`, in a club `club.accounting.manage` |
| `GET /money-accounts/{moneyAccountId}/bank-lines` | List what the bank says. Newest first. Lines that are new come with suggestions | ?(status), (cursor), (limit) | StatementLine list | `finance.report.view`, in a club `club.accounting.view` |
| `POST /bank-lines/{bankLineId}/match` | Match a line with entries of the books. Together the entries have to be what the bank says | journal_line_ids |  | `finance.bank.reconcile`, in a club `club.accounting.manage` |
| `POST /bank-lines/{bankLineId}/record` | Record money that came in as payments. Needs the permission to record payments as well | method, payments |  | `finance.bank.reconcile`, in a club `club.accounting.manage` |
| `POST /bank-lines/{bankLineId}/set-aside` | Set a line aside | reason |  | `finance.bank.reconcile`, in a club `club.accounting.manage` |
| `POST /bank-lines/{bankLineId}/reopen` | Undo what was decided about a line. Payments that were recorded from it stay |  |  | `finance.bank.reconcile`, in a club `club.accounting.manage` |
| `GET /books/{bookId}/tally` | Download all postings of some days for Tally. The download is recorded in the activity log | ?from, until | application/xml | `finance.report.export`, in a club `club.accounting.view` |
| `GET /clubs/{clubId}/books` | Show the books of a club. An empty list until they are opened |  | Book list | `club.accounting.view` |
| `POST /clubs/{clubId}/books` | Open the books of a club | (legal_entity), year_starts_on | Created | `club.accounting.manage` |
| `GET /books/{bookId}/budget` | Compare the budget with what was spent. For the current financial year if none is named | ?(year_id) | Budget | `finance.report.view`, in a club `club.accounting.view` |
| `PUT /books/{bookId}/budget` | Change the budget of some accounts. A budget stops nobody. Purchases that go over it show a warning | year_id, lines |  | `finance.budget.manage`, in a club `club.accounting.manage` |
| `GET /books/{bookId}/budget-months` | Compare the budget with what was spent, month by month. A yearly budget is split evenly over the months that nobody set by hand | ?(year_id) | MonthlyBudget | `finance.report.view`, in a club `club.accounting.view` |
| `PUT /books/{bookId}/budget-months` | Set some months of a budget by hand. What is left of the year is split over the other months | year_id, account_id, months |  | `finance.budget.manage`, in a club `club.accounting.manage` |

## Bills

Charges, bills, payments, expenses and corrections.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /books/{bookId}/taxes` | List taxes |  | Tax list | `finance.report.view` |
| `POST /books/{bookId}/taxes` | Add a tax. The application suggests no rate. A note says who confirmed it | name, rate_basis_points, account_id, basis, (kind) | Created | `finance.account.manage` |
| `PATCH /taxes/{taxId}` | Change a tax for bills that are prepared from now on | name, rate_basis_points, account_id, basis, status, version, (kind) |  | `finance.account.manage` |
| `GET /books/{bookId}/charges` | List what units pay every month |  | Charge list | `finance.report.view` |
| `POST /books/{bookId}/charges` | Add a monthly charge | name, account_id, method, (amount_minor), (steps), (units), (unit_types), (tax_ids), first_month, (last_month), (meter_id), (building_ids), (occupancy) | Created | `finance.account.manage` |
| `POST /charges/{chargeId}/change` | Change a charge from a month on. Months before keep the old charge. A charge that no bill has used is corrected in place | name, account_id, method, (amount_minor), (steps), (units), (unit_types), (tax_ids), first_month, (last_month), version, (meter_id), (building_ids), (occupancy) | Created | `finance.account.manage` |
| `POST /charges/{chargeId}/end` | End a charge | last_month, version |  | `finance.account.manage` |
| `GET /books/{bookId}/billing-runs` | List sets of bills. Newest first | ?(cursor), (limit) | BillingRunListItem list | `finance.invoice.create` |
| `POST /books/{bookId}/billing-runs` | Prepare the bills of a month, or extra bills. Nobody gets them until someone else has approved them. A month has only one set | (month), (title), issue_on, (due_on), (extra) | Created | `finance.invoice.create` |
| `GET /billing-runs/{billingRunId}` | Show a set of bills |  | BillingRun | `finance.invoice.view` |
| `GET /billing-runs/{billingRunId}/invoices` | List the bills of a set. Ordered by unit | ?(cursor), (limit) | RunBill list | `finance.invoice.view` |
| `POST /billing-runs/{billingRunId}/prepare` | Work out the bills of a month anew |  |  | `finance.invoice.create` |
| `POST /billing-runs/{billingRunId}/submit` | Ask for approval |  |  | `finance.invoice.create` |
| `POST /billing-runs/{billingRunId}/approve` | Approve and send the bills. Numbers and posts each bill, uses what was paid ahead and tells the owners. Not by whoever asked for approval |  |  | `finance.invoice.approve` |
| `POST /billing-runs/{billingRunId}/reject` | Return the bills to those who prepared them | reason |  | `finance.invoice.approve` |
| `POST /billing-runs/{billingRunId}/discard` | Discard bills that were not sent |  |  | `finance.invoice.create` |
| `GET /societies/{societyId}/dues` | Show what units owe. Owners get their own units | ?(unit_id), (mine) | Dues | `finance.invoice.view` |
| `GET /books/{bookId}/invoices` | List bills. Newest first. Owners get those of their units | ?(unit_id), (state), (search), (mine), (cursor), (limit) | BillListItem list | `finance.invoice.view` |
| `GET /invoices/{invoiceId}` | Show a bill |  | Bill | `finance.invoice.view` |
| `GET /books/{bookId}/payments` | List payments. Newest first. Owners get those of their units | ?(unit_id), (search), (mine), (cursor), (limit) | PaymentListItem list | `finance.invoice.view` |
| `POST /books/{bookId}/payments` | Record money that came in. It pays the bill that was named, then the oldest one. What is left counts for the next bills | unit_id, payer, money_account_id, method, (reference), received_on, amount_minor, (note), (invoice_id), (purpose_account_id) | Created | `finance.payment.record` |
| `GET /payments/{paymentId}` | Show a payment and its receipt |  | Payment | `finance.invoice.view` |
| `GET /books/{bookId}/expenses` | List expenses. Newest first | ?(search), (cursor), (limit) | ExpenseListItem list | `finance.report.view`, in a club `club.accounting.view` |
| `POST /books/{bookId}/expenses` | Record money that was paid | paid_on, payee, description, account_id, money_account_id, method, (reference), amount_minor | Created | `finance.expense.record`, in a club `club.accounting.manage` |
| `GET /expenses/{expenseId}` | Show an expense |  | Expense | `finance.report.view`, in a club `club.accounting.view` |
| `PUT /expenses/{expenseId}/receipt` | Add the receipt of an expense. Only once | file |  | `finance.expense.record`, in a club `club.accounting.manage` |
| `GET /expenses/{expenseId}/receipt` | Get a link to the receipt. The link works for one minute |  | Download | `finance.report.view`, in a club `club.accounting.view` |
| `GET /books/{bookId}/payers` | List shops and others who pay without owning a home |  | PayerListItem list | `finance.invoice.view` |
| `POST /books/{bookId}/payers` | Add somebody who pays without owning a home | name, kind, (contact), (phone), (email), (address), (tax_number), (note) | Created | `finance.invoice.create` |
| `GET /payers/{payerId}` | Show a payer with their monthly amounts and bills |  | Payer | `finance.invoice.view` |
| `PATCH /payers/{payerId}` | Change a payer. Bills that are written already stay as they are | name, kind, (contact), (phone), (email), (address), (tax_number), (note), status, version |  | `finance.invoice.create` |
| `POST /payers/{payerId}/dues` | Add an amount that a payer owes every month | name, account_id, amount_minor, (tax_ids), first_month, (last_month) | Created | `finance.invoice.create` |
| `POST /payers/{payerId}/link` | Make a link to the bills of a shop or another payer. It works for 90 days without a login and shows only the bills of this payer. An earlier link stops. The link is shown only now |  | NewPayerLink | `finance.invoice.create` |
| `POST /payers/{payerId}/link/stop` | Stop the link to the bills of a payer |  |  | `finance.invoice.create` |
| `POST /bill-links/look` | Show a payer their bills. For whoever has the link. At most the 200 newest | token | OwnBills | Everybody |
| `POST /bill-links/bill` | Show a payer one of their bills. For whoever has the link | token, bill_id | OwnBill | Everybody |
| `POST /payer-dues/{payerDueId}/end` | End a monthly amount | last_month |  | `finance.invoice.create` |
| `DELETE /payer-dues/{payerDueId}` | Remove a monthly amount that is on no bill, or only on bills that were discarded or cancelled |  |  | `finance.invoice.create` |
| `GET /books/{bookId}/payer-runs` | List the sets of bills for shops and others | ?(cursor), (limit) | PayerRunItem list | `finance.invoice.view` |
| `POST /books/{bookId}/payer-runs` | Prepare bills for shops and others. The monthly amounts of everybody, or one bill with lines of its own. Somebody else has to approve them | (month), (payer_id), (title), issue_on, (due_on), (lines) | Created | `finance.invoice.create` |
| `GET /payer-runs/{payerRunId}` | Show a set of bills for shops and others |  | PayerRun | `finance.invoice.view` |
| `POST /payer-runs/{payerRunId}/approve` | Approve bills for shops and others. Numbers and posts each bill. Not by whoever prepared them |  |  | `finance.invoice.approve` |
| `POST /payer-runs/{payerRunId}/reject` | Refuse bills for shops and others | reason |  | `finance.invoice.approve` |
| `POST /payer-runs/{payerRunId}/withdraw` | Take back bills that nobody approved |  |  | `finance.invoice.create` |
| `GET /payer-bills/{payerBillId}` | Show a bill of a payer |  | PayerBill | `finance.invoice.view` |
| `POST /payer-bills/{payerBillId}/payments` | Enter money for a bill of a payer. Never more than is open on the bill | money_account_id, method, (reference), received_on, amount_minor | Created | `finance.payment.record` |
| `GET /books/{bookId}/corrections` | List corrections and refunds. Newest first | ?(cursor), (limit) | CorrectionListItem list | `finance.correction.view`, in a club `club.accounting.view` |
| `POST /books/{bookId}/corrections` | Ask to undo something or to pay money back. Nothing happens until someone else has approved it | kind, subject_id, reason, (amount_minor), (money_account_id), (method), (reference), (lines), (account_id) | Created | `finance.correction.request`, in a club `club.accounting.manage` |
| `POST /payments/{paymentId}/free` | Let money kept for one purpose count for all bills. What it paid stays as it is. The owners hear of it |  |  | `finance.payment.record` |
| `GET /books/{bookId}/bill-settings` | Show what the society decided about its bills |  | BillSettings | `finance.book.manage` |
| `PUT /books/{bookId}/bill-settings` | Change what the society decided about its bills. A new UPI address is announced to everyone who approves money | (upi_id), (upi_name), (auto_bill_day), (move_in_minor), (move_out_minor), (move_account_id), (colour), (footer), version, (prefix) |  | `finance.book.manage` |
| `PUT /books/{bookId}/logo` | Set the logo on the bills | file |  | `finance.book.manage` |
| `GET /books/{bookId}/logo` | Get a link to the logo. The link works for one minute |  | Download | `finance.invoice.view` |
| `DELETE /books/{bookId}/logo` | Remove the logo |  |  | `finance.book.manage` |
| `GET /books/{bookId}/deposits` | List deposits. Newest first. Owners get those of their units | ?(held), (search), (mine), (cursor), (limit) | DepositListItem list | `finance.invoice.view` |
| `POST /books/{bookId}/deposits` | Record a deposit that came in. It is owed back and never counts as income | unit_id, purpose, payer, money_account_id, method, (reference), received_on, amount_minor, (booking_id) | Created | `finance.payment.record` |
| `GET /deposits/{depositId}` | Show a deposit and what became of it |  | Deposit | `finance.invoice.view` |
| `GET /books/{bookId}/payment-claims` | List payments that owners reported. Newest first. Owners get those of their units | ?(waiting), (mine), (cursor), (limit) | PaymentClaimListItem list | `finance.invoice.view` |
| `POST /books/{bookId}/payment-claims` | Report a payment to the society. It counts only after the office has seen the money | unit_id, (invoice_id), method, reference, paid_on, amount_minor, (note) | Created | `finance.payment.report` |
| `GET /payment-claims/{paymentClaimId}` | Show a reported payment |  | PaymentClaim | `finance.invoice.view` |
| `POST /payment-claims/{paymentClaimId}/confirm` | Confirm that the money arrived. Records the payment. The office may correct the day and the amount | money_account_id, received_on, (amount_minor) | Created | `finance.payment.record` |
| `POST /payment-claims/{paymentClaimId}/decline` | Say that the money did not arrive | reason |  | `finance.payment.record` |
| `POST /payment-claims/{paymentClaimId}/withdraw` | Take back a report |  |  | `finance.payment.report` |
| `PUT /payment-claims/{paymentClaimId}/photo` | Add a photo of the payment | file |  | `finance.payment.report` |
| `GET /payment-claims/{paymentClaimId}/photo` | Get a link to the photo. The link works for one minute |  | Download | `finance.invoice.view` |
| `GET /books/{bookId}/meters` | List what is measured |  | Meter list | `finance.meter.record` |
| `POST /books/{bookId}/meters` | Add something that is measured | name, measure | Created | `finance.account.manage` |
| `GET /meters/{meterId}/readings` | Show the last reading of every unit |  | MeterReading list | `finance.meter.record` |
| `POST /meters/{meterId}/readings` | Enter what the meters show. The first reading of a unit is where counting begins | read_on, readings |  | `finance.meter.record` |
| `DELETE /meter-readings/{meterReadingId}` | Remove the last reading of a unit. Not once a bill has used it |  |  | `finance.meter.record` |
| `POST /expenses/{expenseId}/approve` | Approve an expense above the limit. Not by whoever entered it |  |  | `finance.correction.approve`, in a club `club.accounting.manage` |
| `POST /expenses/{expenseId}/reject` | Reject an expense | reason |  | `finance.correction.approve`, in a club `club.accounting.manage` |
| `POST /expenses/{expenseId}/withdraw` | Take back an expense that waits |  |  | `finance.expense.record`, in a club `club.accounting.manage` |
| `GET /corrections/{correctionId}` | Show a correction |  | Correction | `finance.correction.view`, in a club `club.accounting.view` |
| `POST /corrections/{correctionId}/approve` | Approve and carry out a correction. Posts the opposite of the first entry, or the refund. Not by whoever asked for it |  |  | `finance.correction.approve`, in a club `club.accounting.manage` |
| `POST /corrections/{correctionId}/reject` | Reject a correction | reason |  | `finance.correction.approve`, in a club `club.accounting.manage` |
| `POST /corrections/{correctionId}/withdraw` | Withdraw a correction |  |  | `finance.correction.request`, in a club `club.accounting.manage` |

## Shared places

The hall, the guest room and other places that residents can book.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/place-settings` | Show what holds for all shared places |  | PlaceSettings | `amenity.place.manage` |
| `PUT /societies/{societyId}/place-settings` | Set what holds for all shared places | block_late_dues, block_after_days, version, pause_on, pause_after, pause_within_days, pause_days |  | `amenity.place.manage` |
| `GET /societies/{societyId}/places` | List the places that can be booked. Those who manage them also get closed ones |  | Places | `amenity.place.view` |
| `POST /societies/{societyId}/places` | Add a place | name, (description), (rules), slot_minutes, max_slots, gap_minutes, bookings_at_once, max_people, price_minor, (account_id), deposit_minor, needs_approval, book_ahead_days, (max_per_month), (group_id), can_repeat, free_cancel_hours, keep_percent, hours, prices, extras | Created | `amenity.place.manage` |
| `PATCH /places/{placeId}` | Change a place. What is booked already keeps its time, price and rules. `STILL_BOOKED` when it is closed while something is booked | name, (description), (rules), slot_minutes, max_slots, gap_minutes, bookings_at_once, max_people, price_minor, (account_id), deposit_minor, needs_approval, book_ahead_days, (max_per_month), (group_id), can_repeat, free_cancel_hours, keep_percent, hours, prices, extras, status, version, (check_in) |  | `amenity.place.manage` |
| `GET /places/{placeId}/availability` | Show the times of a place. Nobody learns who has booked | ?(from), (days) | PlaceAvailability | `amenity.place.view` |
| `POST /places/{placeId}/closures` | Close a place for some time. `BOOKED_TIMES` when something is booked and `cancel_bookings` is not true. Cancelled bookings cost nothing | starts_at, ends_at, reason, (cancel_bookings) | Created | `amenity.place.manage` |
| `POST /societies/{societyId}/place-groups` | Put places that are alike under one limit | name, max_per_month | Created | `amenity.place.manage` |
| `PATCH /place-groups/{placeGroupId}` | Change a group of places | name, max_per_month, version |  | `amenity.place.manage` |
| `DELETE /place-groups/{placeGroupId}` | Remove a group of places. The places stay, with only their own limit |  |  | `amenity.place.manage` |
| `POST /places/{placeId}/holidays` | Close a place on whole days. `BOOKED_TIMES` when something is booked and `cancel_bookings` is not true | days, (cancel_bookings) |  | `amenity.place.manage` |
| `GET /societies/{societyId}/place-waiting` | List who waits for a time. Residents get what their own home waits for |  | PlaceWaiting list | `amenity.booking.view` |
| `POST /places/{placeId}/waiting` | Wait for a time that is taken. When it becomes free, the first in line has 12 hours to book it | unit_id, starts_at, slots | Created | `amenity.booking.create` |
| `DELETE /place-waiting/{placeWaitingId}` | Stop waiting for a time, or turn it down |  |  | `amenity.booking.create` |
| `DELETE /place-closures/{placeClosureId}` | Open a place again |  |  | `amenity.place.manage` |
| `GET /societies/{societyId}/place-bookings` | List bookings of shared places. Earliest first, at most 500. Residents get those of their home | ?(from), (until), (place_id), (waiting), (ended), (mine) | PlaceBookings | `amenity.booking.view` |
| `POST /places/{placeId}/bookings` | Book a place. `TIME_TAKEN`, `LIMIT_REACHED`, `TOO_FAR_AHEAD`, `PRICE_CHANGED`, `BOOKING_PAUSED`, or `SOME_TAKEN` when some weeks of a series are not free. Returns the first of a series | unit_id, starts_at, slots, people, (purpose), (extras), price_minor, weeks, (skip_taken) | Created | `amenity.booking.create` |
| `GET /place-bookings/{placeBookingId}` | Show a booking |  | PlaceBooking | `amenity.booking.view` |
| `POST /place-bookings/{placeBookingId}/approve` | Accept a booking. Not by whoever asked for it |  |  | `amenity.booking.approve` |
| `POST /place-bookings/{placeBookingId}/decline` | Turn a booking down | reason |  | `amenity.booking.approve` |
| `POST /place-bookings/{placeBookingId}/attendance` | Say whether a home came to its booking. Only for places with `check_in`, from an hour before the start until a week after the end. It can be corrected | came |  | `amenity.booking.approve` |
| `GET /societies/{societyId}/place-pauses` | List homes that cannot book now. Everyone sees their own homes, and the office all |  | PlacePause list | `amenity.booking.view` |
| `POST /place-pauses/{placePauseId}/lift` | Let a home book again. Not for the own home | reason |  | `amenity.booking.approve` |
| `POST /units/{unitId}/place-bookings/cancel` | Cancel several bookings of a home that moves out. Without a charge, and all of them or none. `ALREADY_BILLED` when one is on a bill | booking_ids, reason |  | `amenity.booking.approve` |
| `POST /place-bookings/{placeBookingId}/cancel` | Cancel a booking. A home pays what the rules of the booking say, and sends what it was told: `COST_CHANGED` when it is more now. The office decides itself what is kept, and gives a reason. `ALREADY_BILLED` once it is on a bill | (reason), keep_minor, (later) |  | `amenity.booking.view` |

## Polls

Polls and surveys. They show opinions and are no legal vote.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/polls` | List polls. Open ones first, at most 200. Residents get those that they can or could answer | ?(group_id) | PollList | `society.poll.view` |
| `POST /societies/{societyId}/polls` | Write a poll. It is a draft until it is opened. Whoever looks after a group writes polls for that group | group_id, title, description, voters, counts, secret, last_day, questions | Created | `society.poll.manage` |
| `GET /polls/{pollId}` | Show a poll. With the result once it is closed. The result of a secret poll with fewer than five answers is shown to nobody |  | Poll | `society.poll.view` |
| `PATCH /polls/{pollId}` | Change a draft. `NOT_A_DRAFT` once it is open. The group stays as it is | group_id, title, description, voters, counts, secret, last_day, questions, version |  | `society.poll.manage` |
| `POST /polls/{pollId}/open` | Open a poll. From then on the questions, who may answer and whether it is secret stay as they are. `NOBODY_TO_REACH`, `TOO_FEW_TO_BE_SECRET` or `DAY_PASSED` |  |  | `society.poll.manage` |
| `POST /polls/{pollId}/extend` | Give more time to answer | last_day |  | `society.poll.manage` |
| `POST /polls/{pollId}/withdraw` | Stop a poll without a result | reason |  | `society.poll.manage` |
| `PUT /polls/{pollId}/answer` | Answer a poll. A later answer takes the place of the earlier one, until the poll closes. `NOT_OPEN`, `NOT_YOURS_TO_ANSWER` or `CANNOT_CHANGE` | unit_id, answers |  | `society.poll.answer` |
| `GET /polls/{pollId}/answers` | Show who chose what. Only for those who manage the poll. `SECRET` for a secret poll, and `NOT_CLOSED` before the end |  | PollNames | `society.poll.view` |

## Neighbours

Adverts between neighbours, conversations about them, and pets.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/pets` | List pets. Residents get those of their homes and those that neighbours share. The office gets all |  | PetList | `community.pet.view` |
| `POST /units/{unitId}/pets` | Enter a pet | name, kind, shared, (vaccinated_on), (vaccination_due) | Created | `community.pet.manage` |
| `PATCH /pets/{petId}` | Change a pet | name, kind, shared, (vaccinated_on), (vaccination_due), version |  | `community.pet.manage` |
| `DELETE /pets/{petId}` | Remove a pet |  |  | `community.pet.manage` |
| `PUT /pets/{petId}/photo` | Add a photo of a pet. A new photo takes the place of the one before | file |  | `community.pet.manage` |
| `GET /pets/{petId}/photo` | Get a link to the photo. The link works for one minute |  | Download | `community.pet.view` |
| `GET /societies/{societyId}/community-settings` | Show the rules for adverts |  | ShownCommunitySettings | `community.advert.view` |
| `PUT /societies/{societyId}/community-settings` | Set the rules for adverts | adverts_on, rules, (own_words), (shops_on) |  | `community.advert.moderate` |
| `GET /societies/{societyId}/adverts` | List adverts. Those that neighbours can see, the reader's own, or for the office those that were reported or removed | ?(cursor), (limit), (list), (kind), (search) | AdvertListItem list | `community.advert.view` |
| `POST /societies/{societyId}/adverts` | Write an advert. It stays for 30 days, and what the office recommends for a year. Residents need `community.advert.create`, and the office `community.advert.moderate` | kind, title, body, (price_minor), price_per, (phone), (unit_id), by_office | Created | `community.advert.view` |
| `GET /adverts/{advertId}` | Show an advert |  | Advert | `community.advert.view` |
| `PATCH /adverts/{advertId}` | Change an advert. Only for its author, or for the office if it recommends the service | title, body, (price_minor), price_per, (phone), version |  | `community.advert.view` |
| `POST /adverts/{advertId}/end` | End an advert |  |  | `community.advert.view` |
| `POST /adverts/{advertId}/renew` | Renew an advert. Possible in the last week and after the end |  |  | `community.advert.view` |
| `POST /adverts/{advertId}/photos` | Add a photo to an advert. At most 5 | file |  | `community.advert.view` |
| `GET /advert-photos/{advertPhotoId}` | Get a link to a photo. The link works for one minute |  | Download | `community.advert.view` |
| `DELETE /advert-photos/{advertPhotoId}` | Remove a photo |  |  | `community.advert.view` |
| `POST /adverts/{advertId}/report` | Report an advert. The third home that reports it hides it until the office has decided | reason, (words) |  | `community.advert.create` |
| `POST /adverts/{advertId}/remove` | Remove an advert. The author reads the reason | reason |  | `community.advert.moderate` |
| `POST /adverts/{advertId}/keep` | Say that nothing is wrong with an advert. A hidden or removed one can be seen again |  |  | `community.advert.moderate` |
| `POST /adverts/{advertId}/messages` | Write to the author of an advert. Starts a conversation that only the two can read, or goes on with it | words | Created | `community.advert.create` |
| `GET /societies/{societyId}/shops` | List small shops. For the office also those that it removed |  | Shops | `community.advert.view` |
| `POST /societies/{societyId}/shops` | Open a small shop. One for each person who owns or lives in a home here | name, about, (terms) | Created | `community.advert.create` |
| `GET /shops/{shopId}` | Show a shop |  | Shop | `community.advert.view` |
| `PATCH /shops/{shopId}` | Change your shop | name, about, (terms), takes_orders, version |  | `community.advert.create` |
| `POST /shops/{shopId}/close` | Close your shop. Open orders are turned down |  |  | `community.advert.create` |
| `POST /shops/{shopId}/report` | Report a shop | reason, (words) |  | `community.advert.create` |
| `POST /shops/{shopId}/remove` | Remove a shop. Open orders are turned down. The owner reads the reason | reason |  | `community.advert.moderate` |
| `POST /shops/{shopId}/keep` | Say that nothing is wrong with a shop. A removed one can be seen again |  |  | `community.advert.moderate` |
| `POST /shops/{shopId}/items` | Add something to your shop. At most 50 | name, (about), price_minor, unit, available | Created | `community.advert.create` |
| `PATCH /shop-items/{shopItemId}` | Change something in your shop | name, (about), price_minor, unit, available |  | `community.advert.create` |
| `DELETE /shop-items/{shopItemId}` | Take something out of your shop |  |  | `community.advert.create` |
| `PUT /shop-items/{shopItemId}/photo` | Set the photo of something in your shop | file |  | `community.advert.create` |
| `GET /shop-items/{shopItemId}/photo` | Get a link to a photo. The link works for one minute |  | Download | `community.advert.view` |
| `POST /shops/{shopId}/orders` | Order from a shop. Send the total that the buyer saw: `PRICE_CHANGED` when it is another one now. The two of them settle the payment | items, unit_id, (note), (wanted_on), total_minor | Created | `community.advert.create` |
| `GET /societies/{societyId}/shop-orders` | List orders. What you ordered, or what others ordered from your shop | ?(cursor), (limit), (list), (open) | ShopOrderItem list | `community.advert.view` |
| `GET /shop-orders/{shopOrderId}` | Show an order. Only for the two people whom it concerns |  | ShopOrder | `community.advert.view` |
| `POST /shop-orders/{shopOrderId}/status` | Move an order on. `can` of the order says what is possible. Turning it down needs a reason | status, (reason) |  | `community.advert.create` |
| `GET /societies/{societyId}/house-rules` | Show whether you agreed to the house rules |  | HouseRules | `community.advert.view` |
| `POST /societies/{societyId}/house-rules/accept` | Agree to the house rules. Residents have to do this once before they write to others | version |  | `community.advert.create` |
| `GET /societies/{societyId}/blocked-people` | List whom you blocked |  | BlockedPeople | `community.advert.view` |
| `POST /societies/{societyId}/blocked-people` | Block a neighbour. Names them by something that they wrote. Neither sees adverts of the other or can write to them, and what the blocked one writes to a group does not arrive. They are not told. Notices from the office always arrive | (advert_id), (talk_id), (notice_id), (shop_id), (shop_order_id) |  | `community.advert.create` |
| `DELETE /blocked-people/{blockedPersonId}` | Unblock a neighbour |  |  | `community.advert.create` |
| `GET /societies/{societyId}/reported-posts` | List reported conversations and group notices | ?(cursor), (limit), (list) | ReportedPostItem list | `community.advert.moderate` |
| `POST /societies/{societyId}/reported-posts` | Report a conversation or a notice of a group. Whoever reports a conversation shows it to the office, up to this moment | (talk_id), (notice_id), reason, (words) |  | `community.advert.create` |
| `GET /reported-posts/{reportedPostId}` | Show what somebody reported |  | ReportedPost | `community.advert.moderate` |
| `POST /reported-posts/{reportedPostId}/decide` | Decide about what was reported. Removes the notice or stops the conversation, or says that nothing is wrong. It counts for everyone who reported the same | remove, reason |  | `community.advert.moderate` |
| `GET /advert-talks/{advertTalkId}` | Show a conversation |  | AdvertTalk | `community.advert.view` |
| `POST /advert-talks/{advertTalkId}/messages` | Write in a conversation | words |  | `community.advert.create` |
| `POST /advert-talks/{advertTalkId}/stop` | Stop a conversation. Then neither of the two can write in it |  |  | `community.advert.create` |

## Groups

Groups of residents with notices and polls of their own.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/groups` | List groups |  | GroupList | `society.group.view` |
| `POST /societies/{societyId}/groups` | Make a group | name, description, building_id, asks_first, lead_id | Created | `society.group.manage` |
| `GET /societies/{societyId}/unit-people` | Find residents with a login. At most 20, to choose who looks after a group | ?(q) | UnitPeople | `society.group.manage` |
| `GET /groups/{groupId}` | Show a group. Members and notices only for those who belong to it or manage it |  | Group | `society.group.view` |
| `PATCH /groups/{groupId}` | Change a group. Only the office closes a group or opens it again | name, description, asks_first, status, version |  | `society.group.manage` |
| `POST /groups/{groupId}/join` | Join a group. Or ask to, where whoever looks after the group decides |  |  | `society.group.join` |
| `POST /groups/{groupId}/leave` | Leave a group. `LAST_LEAD` for the only one who looks after it |  |  | `society.group.join` |
| `POST /groups/{groupId}/leads` | Let a resident look after a group. Only for the office | user_id |  | `society.group.manage` |
| `POST /groups/{groupId}/notices` | Write to a group. It is published at once and reaches only the people of the group | title, body | Created | `society.group.manage` |
| `POST /group-notices/{noticeId}/withdraw` | Withdraw a notice of a group | reason |  | `society.group.manage` |
| `POST /group-members/{groupMemberId}/accept` | Let someone join |  |  | `society.group.manage` |
| `DELETE /group-members/{groupMemberId}` | Take someone out, or turn them down. Of someone who looks after the group it takes only that, and only the office does it |  |  | `society.group.manage` |

## Clubs

Clubs with their members, bookings, events, restaurant and bills.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/clubs` | List the clubs that the reader can see |  | ClubListItem list | `club.club.view` |
| `POST /societies/{societyId}/clubs` | Add a club | name, (description), (contact), (accepts_outsiders) | Created | `club.club.create` |
| `POST /societies/{societyId}/club-check` | Check the card of a member. `CARD_UNKNOWN` for a card that is not valid or was replaced | code | ClubCardResult | `club.membership.check` |
| `GET /clubs/{clubId}` | Show a club |  | Club | `club.club.view` |
| `PATCH /clubs/{clubId}` | Change the details and rules of a club. Bookings keep the rules they were made with | name, (description), (contact), status, accepts_outsiders, due_days, block_after_days, full_refund_hours, part_refund_hours, part_refund_percent, waitlist_until_hours, version |  | `club.settings.manage` |
| `GET /clubs/{clubId}/plans` | List the plans of a club |  | ClubPlan list | `club.club.view` |
| `POST /clubs/{clubId}/plans` | Add a plan | name, (description), kind, period, price_minor, (max_people) | Created | `club.settings.manage` |
| `PATCH /club-plans/{clubPlanId}` | Change a plan. Counts for memberships that begin or are renewed from now on | name, (description), price_minor, (max_people), status, version |  | `club.settings.manage` |
| `GET /clubs/{clubId}/report` | Show how a club was used | ?(from), (until) | ClubReport | `club.membership.view` |
| `GET /clubs/{clubId}/tills` | List where payments can go |  | ClubTill list | `club.payment.record` |
| `GET /clubs/{clubId}/household` | List the reader and whoever shares a unit with them |  | ClubNeighbour list | `club.membership.apply` |
| `POST /clubs/{clubId}/applications` | Ask to become a member | plan_id, (resident_ids), (company), (note) | Created | `club.membership.apply` |
| `GET /clubs/{clubId}/residents` | Search people who own or live in a unit | ?(search) | ClubNeighbour list | `club.membership.manage` |
| `GET /clubs/{clubId}/memberships` | List memberships | ?(state), (search), (cursor), (limit) | ClubMembershipListItem list | `club.membership.view` |
| `POST /clubs/{clubId}/memberships` | Make someone a member | plan_id, people, (company), (note), (starts_on) | Created | `club.membership.manage` |
| `GET /club-memberships/{clubMembershipId}` | Show a membership |  | ClubMembership | `club.membership.view` |
| `POST /club-memberships/{clubMembershipId}/approve` | Accept a request | (starts_on) |  | `club.membership.manage` |
| `POST /club-memberships/{clubMembershipId}/decline` | Decline a request | reason |  | `club.membership.manage` |
| `POST /club-memberships/{clubMembershipId}/withdraw` | Take a request back |  |  | `club.membership.apply` |
| `POST /club-memberships/{clubMembershipId}/renew` | Add the next term. For the main member and the office | (plan_id) |  | `club.membership.view` |
| `PUT /club-memberships/{clubMembershipId}/people` | Change who shares a membership. For the main member and the office | people, version |  | `club.membership.view` |
| `POST /club-memberships/{clubMembershipId}/suspend` | Suspend a membership | reason |  | `club.membership.manage` |
| `POST /club-memberships/{clubMembershipId}/resume` | Let a suspended membership count again |  |  | `club.membership.manage` |
| `POST /club-memberships/{clubMembershipId}/end` | End a membership. Cancels its bookings, with everything paid back | reason |  | `club.membership.manage` |
| `POST /club-memberships/{clubMembershipId}/lenient` | Let a member book although a bill is late | until, reason |  | `club.booking.approve` |
| `GET /club-people/{clubPersonId}/card` | Show the card of a member |  | ClubCard | `club.membership.view` |
| `POST /club-people/{clubPersonId}/card` | Replace a card. The old one stops working |  |  | `club.membership.view` |
| `GET /clubs/{clubId}/facilities` | List facilities with their hours |  | ClubFacility list | `club.club.view` |
| `POST /clubs/{clubId}/facilities` | Add a facility | kind, name, (description), slot_minutes, whole, price_minor, guest_fee_minor, max_guests, book_ahead_days, (max_open), resources, hours | Created | `club.settings.manage` |
| `PUT /facilities/{facilityId}` | Change a facility. What is booked stays as it is | name, (description), slot_minutes, whole, price_minor, guest_fee_minor, max_guests, book_ahead_days, (max_open), status, resources, hours, version |  | `club.settings.manage` |
| `GET /facilities/{facilityId}/availability` | Show the slots of a day | ?(day) | ClubAvailability | `club.club.view` |
| `POST /facilities/{facilityId}/closures` | Close a facility for some time. `BOOKED_TIMES` when something is booked and `cancel_bookings` is not true | starts_at, ends_at, reason, (cancel_bookings) | Created | `club.settings.manage` |
| `POST /facility-closures/{facilityClosureId}/remove` | Open a facility again |  |  | `club.settings.manage` |
| `GET /clubs/{clubId}/events` | List events and classes | ?(past) | ClubEventItem list | `club.club.view` |
| `POST /clubs/{clubId}/events` | Add an event or class | kind, title, (description), (led_by), (place), (resource_id), capacity, price_minor, guest_fee_minor, max_guests, starts_at, ends_at, weeks | Created | `club.settings.manage` |
| `GET /club-events/{clubEventId}` | Show an event |  | ClubEvent | `club.club.view` |
| `PATCH /club-events/{clubEventId}` | Change what is said about an event | title, (description), (led_by), (place), version |  | `club.settings.manage` |
| `POST /club-events/{clubEventId}/sessions` | Add dates to an event | starts_at, ends_at, weeks |  | `club.settings.manage` |
| `POST /club-events/{clubEventId}/cancel` | Cancel an event | reason |  | `club.settings.manage` |
| `POST /club-sessions/{clubSessionId}/cancel` | Cancel one date of an event | reason |  | `club.settings.manage` |
| `GET /clubs/{clubId}/bookings` | List bookings. Earliest first, at most 500. Members get their own | ?(from), (until), (membership_id), (session_id), (mine), (cancelled) | ClubBookingItem list | `club.booking.view` |
| `POST /clubs/{clubId}/bookings` | Book a slot or an event. `NO_PLACE` when it is full. Staff name the membership; members book for their own | (session_id), (facility_id), (starts_at), (resource_id), (membership_id), person_ids, (guests), (wait) | Created | `club.booking.create` |
| `GET /bookings/{bookingId}` | Show a booking |  | ClubBooking | `club.booking.view` |
| `POST /bookings/{bookingId}/take-place` | Take a place that became free while waiting |  |  | `club.booking.create` |
| `POST /bookings/{bookingId}/cancel` | Cancel a booking | (reason), (refund_percent) |  | `club.booking.create` |
| `POST /bookings/{bookingId}/check-in` | Record who came | (positions) |  | `club.booking.checkin` |
| `GET /facilities/{facilityId}/menu` | Show the menu of a restaurant |  | ClubDish list | `club.club.view` |
| `POST /facilities/{facilityId}/menu` | Add something to the menu | section, name, (description), price_minor | Created | `club.settings.manage` |
| `PATCH /menu-items/{menuItemId}` | Change something on the menu | section, name, (description), price_minor, status, version |  | `club.settings.manage` |
| `GET /clubs/{clubId}/orders` | List orders of the restaurant | ?(open), (cursor), (limit) | ClubOrderItem list | `club.order.manage` |
| `POST /facilities/{facilityId}/orders` | Take an order | (resource_id), (membership_id), (customer_name), (note), items | Created | `club.order.manage` |
| `GET /orders/{orderId}` | Show an order |  | ClubOrder | `club.order.manage` |
| `PUT /orders/{orderId}` | Change an order | (resource_id), (membership_id), (customer_name), (note), items, version |  | `club.order.manage` |
| `POST /orders/{orderId}/bill` | Close an order and make its bill | version |  | `club.order.manage` |
| `POST /orders/{orderId}/cancel` | Cancel an order | reason |  | `club.order.manage` |
| `GET /clubs/{clubId}/bills` | List bills of members. Newest first. Members get their own | ?(state), (search), (membership_id), (mine), (cursor), (limit) | ClubBillListItem list | `club.bill.view` |
| `GET /club-bills/{clubBillId}` | Show a bill |  | ClubBill | `club.bill.view` |
| `POST /club-bills/{clubBillId}/payments` | Record a payment | happened_on, amount_minor, method, (reference), money_account_id | Created | `club.payment.record` |
| `POST /club-bills/{clubBillId}/refunds` | Record money that was paid back | happened_on, amount_minor, method, (reference), money_account_id | Created | `club.payment.record` |
| `POST /club-bills/{clubBillId}/credits` | Take something off a bill | amount_minor, reason | Created | `club.accounting.manage` |
| `POST /club-bill-entries/{clubBillEntryId}/undo` | Undo a payment or refund | reason |  | `club.accounting.manage` |

## Purchasing

Vendors, contracts, requests, quotations, orders and bills of vendors.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/purchasing` | Show where the caller can buy. The society and its clubs, each with its limits and what the caller may do there |  | PurchasingPlace list | `procurement.requisition.view` |
| `GET /books/{bookId}/purchasing-options` | Show what forms about buying offer. Vendors and resolutions only for callers who see vendors |  | PurchasingOptions | `procurement.requisition.view` |
| `PUT /books/{bookId}/purchasing-rules` | Set the limits for approvals and quotations. What was asked for approval before keeps the limits of that time | one_approval_minor, two_approvals_minor, quotations_above_minor, quotations_needed, version |  | `procurement.settings.manage` |
| `GET /books/{bookId}/vendors` | List vendors | ?(status), (search), (cursor), (limit) | VendorListItem list | `procurement.vendor.view` |
| `POST /books/{bookId}/vendors` | Add a vendor. Nothing can be ordered from them until someone else has approved them | name, supplies, (tax_number), (address), (email), (phone), (note) | Created | `procurement.vendor.manage` |
| `GET /books/{bookId}/vendor-balances` | Show what vendors billed, were paid and are owed | ?from, until | VendorBalance list | `procurement.vendor.view` |
| `GET /vendors/{vendorId}` | Show a vendor |  | Vendor | `procurement.vendor.view` |
| `PATCH /vendors/{vendorId}` | Change a vendor | name, supplies, (tax_number), (address), (email), (phone), (note), version |  | `procurement.vendor.manage` |
| `POST /vendors/{vendorId}/approve` | Approve a vendor. Not by whoever added them |  |  | `procurement.vendor.approve` |
| `POST /vendors/{vendorId}/decline` | Decline a vendor | reason |  | `procurement.vendor.approve` |
| `POST /vendors/{vendorId}/block` | Stop buying from a vendor. Their logins no longer show anything | reason |  | `procurement.vendor.manage` |
| `POST /vendors/{vendorId}/unblock` | Buy from a vendor again |  |  | `procurement.vendor.approve` |
| `POST /vendors/{vendorId}/contacts` | Add somebody who works for a vendor | name, (email), (phone) | Created | `procurement.vendor.manage` |
| `POST /vendor-contacts/{contactId}/invite` | Give a contact a login. It shows this vendor and nothing else. Can be repeated until they have set a password |  |  | `procurement.vendor.manage` |
| `DELETE /vendor-contacts/{contactId}` | Remove a contact. Their login stops showing the vendor at once |  |  | `procurement.vendor.manage` |
| `POST /vendors/{vendorId}/documents` | Note a paper of a vendor. Its file follows. A reminder comes 30 days before it expires | kind, title, (expires_on) | Created | `procurement.vendor.manage` |
| `POST /vendor-documents/{documentId}/file` | Add the file of a paper. Only once | file |  | `procurement.vendor.manage` |
| `GET /vendor-documents/{documentId}/file` | Open a paper |  | Download | `procurement.vendor.view` |
| `DELETE /vendor-documents/{documentId}` | Remove a paper |  |  | `procurement.vendor.manage` |
| `POST /vendors/{vendorId}/bank-details` | Enter where a vendor is paid. Counts once someone else has approved it. Nothing is paid until then, and nobody can read the number back | holder, bank_name, bank_code, account_number | Created | `procurement.vendor.manage` |
| `POST /vendor-bank-details/{bankDetailsId}/proof` | Add the proof, such as a cancelled cheque. Only once | file |  | `procurement.vendor.manage` |
| `GET /vendor-bank-details/{bankDetailsId}/proof` | Open the proof. The activity log shows who did |  | Download | `procurement.vendor.approve` |
| `POST /vendor-bank-details/{bankDetailsId}/approve` | Approve where a vendor is paid. The approver types the account number from the proof, and both have to be the same | account_number |  | `procurement.vendor.approve` |
| `POST /vendor-bank-details/{bankDetailsId}/decline` | Decline new bank details | reason |  | `procurement.vendor.approve` |
| `POST /vendor-bank-details/{bankDetailsId}/withdraw` | Take back new bank details |  |  | `procurement.vendor.manage` |
| `GET /books/{bookId}/vendor-contracts` | List contracts, the first to end first |  | VendorContractListItem list | `procurement.contract.view` |
| `POST /books/{bookId}/vendor-contracts` | Prepare a contract for approval. Needs as many approvals as an order of the same value | vendor_id, title, (terms), starts_on, ends_on, value_minor, account_id, reminder_days, (renews_id), (resolution_id) | Created | `procurement.contract.manage` |
| `GET /vendor-contracts/{contractId}` | Show a contract |  | VendorContract | `procurement.contract.view` |
| `POST /vendor-contracts/{contractId}/approve` | Take the next step of the approval. Needs `procurement.purchase_order.approve` for the first step and `procurement.purchase_order.confirm` for the second, by different people |  |  | `procurement.contract.view` |
| `POST /vendor-contracts/{contractId}/decline` | Decline a contract. Needs what the waiting step needs | reason |  | `procurement.contract.view` |
| `POST /vendor-contracts/{contractId}/withdraw` | Take a contract back |  |  | `procurement.contract.manage` |
| `POST /vendor-contracts/{contractId}/end` | End a contract before its time | (ended_on), reason |  | `procurement.contract.manage` |
| `POST /vendor-contracts/{contractId}/file` | Add the signed contract. Only once | file |  | `procurement.contract.manage` |
| `GET /vendor-contracts/{contractId}/file` | Open the signed contract |  | Download | `procurement.contract.view` |
| `GET /books/{bookId}/purchase-requisitions` | List what people asked to buy. Some roles see only their own | ?(open), (cursor), (limit) | RequisitionListItem list | `procurement.requisition.view` |
| `POST /books/{bookId}/purchase-requisitions` | Ask to buy something | title, reason, (needed_by), (account_id), (ticket_id), items | Created | `procurement.requisition.create` |
| `GET /purchase-requisitions/{requisitionId}` | Show a request with its quotations |  | Requisition | `procurement.requisition.view` |
| `POST /purchase-requisitions/{requisitionId}/approve` | Take a request on. Allows no spending yet. That is decided when the price is known. Not for one's own request |  |  | `procurement.requisition.decide` |
| `POST /purchase-requisitions/{requisitionId}/decline` | Decline a request | reason |  | `procurement.requisition.decide` |
| `POST /purchase-requisitions/{requisitionId}/withdraw` | Take back one's own request |  |  | `procurement.requisition.create` |
| `POST /purchase-requisitions/{requisitionId}/quotation-requests` | Ask vendors for quotations. Nobody here sees a price until the time is over | (note), closes_at, vendor_ids | Created | `procurement.purchase_order.manage` |
| `POST /quotation-requests/{quotationRequestId}/invitations` | Ask more vendors | vendor_ids |  | `procurement.purchase_order.manage` |
| `POST /quotation-requests/{quotationRequestId}/close` | Open the quotations before the time is over. No more can be sent after that |  |  | `procurement.purchase_order.manage` |
| `POST /quotation-requests/{quotationRequestId}/cancel` | Cancel a request for quotations |  |  | `procurement.purchase_order.manage` |
| `POST /quotation-requests/{quotationRequestId}/quotations` | Enter a quotation that came on paper or by email. Cannot replace one that the vendor sent here | vendor_id, items, other_minor, (delivery_days), (valid_until), (terms) | Created | `procurement.purchase_order.manage` |
| `POST /quotations/{quotationId}/file` | Add the paper of a quotation. While quotations are open | file |  | `procurement.purchase_order.manage` |
| `GET /quotations/{quotationId}/file` | Open the paper of a quotation. Once the time for quotations is over |  | Download | `procurement.requisition.view` |
| `POST /purchase-requisitions/{requisitionId}/orders` | Prepare an order for approval. If there are quotations, the price is that of the quotation. An amount above the first limit needs two approvals, and above the second a resolution as well | vendor_id, account_id, deliver_by, (terms), (items), (other_minor), (few_quotations_reason), (choice_reason), (resolution_id) | Created | `procurement.purchase_order.manage` |
| `GET /books/{bookId}/purchase-orders` | List orders. Some roles see only those for their own requests | ?(open), (cursor), (limit) | PurchaseOrderListItem list | `procurement.purchase_order.view` |
| `GET /purchase-orders/{orderId}` | Show an order |  | PurchaseOrder | `procurement.purchase_order.view` |
| `POST /purchase-orders/{orderId}/approve` | Take the next step of the approval. Needs `procurement.purchase_order.approve` for the first step and `procurement.purchase_order.confirm` for the second. Whoever asked for the thing, prepared the order or took the first step cannot |  |  | `procurement.purchase_order.view` |
| `POST /purchase-orders/{orderId}/decline` | Decline an order. Needs what the waiting step needs | reason |  | `procurement.purchase_order.view` |
| `POST /purchase-orders/{orderId}/withdraw` | Take an order back before it is approved |  |  | `procurement.purchase_order.manage` |
| `POST /purchase-orders/{orderId}/cancel` | Cancel what has not arrived | reason |  | `procurement.purchase_order.manage` |
| `POST /purchase-orders/{orderId}/receipts` | Record what was delivered. Things from the store go into it at once | received_on, (note), items | Created | `procurement.receipt.record` |
| `POST /purchase-orders/{orderId}/rating` | Rate how an order went | rating, (note) |  | `procurement.receipt.record` |
| `GET /books/{bookId}/vendor-bills` | List bills of vendors | ?(open), (vendor_id), (order_id), (contract_id), (cursor), (limit) | VendorBillListItem list | `procurement.vendor.view` |
| `POST /books/{bookId}/vendor-bills` | Enter a bill of a vendor. Without an order or contract it needs as many approvals as an order of the same amount | (vendor_id), (order_id), (contract_id), vendor_number, description, billed_on, due_on, (account_id), total_minor, (resolution_id) | Created | `procurement.bill.record` |
| `GET /vendor-bills/{billId}` | Show a bill of a vendor |  | VendorBill | `procurement.vendor.view` |
| `POST /vendor-bills/{billId}/file` | Add the bill itself. Only once, before it is decided | file |  | `procurement.bill.record` |
| `GET /vendor-bills/{billId}/file` | Open the bill itself |  | Download | `procurement.vendor.view` |
| `POST /vendor-bills/{billId}/approve` | Take the next step of the approval. After the last step the bill is in the books. Needs `procurement.bill.approve`, or `procurement.purchase_order.confirm` for a second step | (mismatch_reason) |  | `procurement.vendor.view` |
| `POST /vendor-bills/{billId}/decline` | Decline a bill. Needs what the waiting step needs | reason |  | `procurement.vendor.view` |
| `POST /vendor-bills/{billId}/withdraw` | Take a bill back before it is approved |  |  | `procurement.bill.record` |
| `POST /vendor-bills/{billId}/cancel` | Take an approved bill out of the books. With a second entry, by someone else than whoever entered the bill | reason |  | `procurement.bill.approve` |
| `POST /vendor-bills/{billId}/payments` | Record a payment to a vendor. A transfer needs approved bank details. Nothing is paid while new ones wait for approval | paid_on, amount_minor, method, (reference), money_account_id, (withheld_minor), (withheld_tax_id) | Created | `procurement.bill.pay` |
| `POST /vendor-payments/{paymentId}/undo` | Take back a payment. By someone else than whoever entered it | reason |  | `procurement.bill.pay` |

## Vendors

What vendors see and send themselves.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /vendor-portal` | List the vendors that the caller works for |  | PortalVendor list | `procurement.portal.view` |
| `GET /vendor-portal/vendors/{vendorId}` | Show everything about one of them |  | PortalVendorDetails | `procurement.portal.view` |
| `POST /vendor-portal/vendors/{vendorId}/documents` | Note a paper | kind, title, (expires_on) | Created | `procurement.portal.use` |
| `POST /vendor-portal/documents/{documentId}/file` | Add the file of a paper | file |  | `procurement.portal.use` |
| `GET /vendor-portal/documents/{documentId}/file` | Open a paper |  | Download | `procurement.portal.view` |
| `POST /vendor-portal/vendors/{vendorId}/bank-details` | Say where to pay. Counts once it was checked | holder, bank_name, bank_code, account_number | Created | `procurement.portal.use` |
| `POST /vendor-portal/bank-details/{bankDetailsId}/proof` | Add the proof, such as a cancelled cheque | file |  | `procurement.portal.use` |
| `GET /vendor-portal/quotation-requests/{invitationId}` | Show what a quotation is asked for |  | PortalInvitationDetails | `procurement.portal.view` |
| `PUT /vendor-portal/quotation-requests/{invitationId}/quotation` | Send a quotation or change it. Until the time is over, nobody else sees the prices | items, other_minor, (delivery_days), (valid_until), (terms) | Created | `procurement.portal.use` |
| `POST /vendor-portal/quotation-requests/{invitationId}/decline` | Say that no quotation will come |  |  | `procurement.portal.use` |
| `POST /vendor-portal/quotations/{quotationId}/file` | Add a file to one's quotation | file |  | `procurement.portal.use` |
| `GET /vendor-portal/orders/{orderId}` | Show an order |  | PortalOrder | `procurement.portal.view` |
| `POST /vendor-portal/orders/{orderId}/confirm` | Say that the order will be delivered |  |  | `procurement.portal.use` |
| `GET /vendor-portal/contracts/{contractId}/file` | Open a signed contract |  | Download | `procurement.portal.view` |
| `POST /vendor-portal/vendors/{vendorId}/bills` | Send a bill for an order or contract | (vendor_id), (order_id), (contract_id), vendor_number, description, billed_on, due_on, (account_id), total_minor, (resolution_id) | Created | `procurement.portal.use` |
| `POST /vendor-portal/bills/{billId}/file` | Add the bill itself | file |  | `procurement.portal.use` |
| `GET /vendor-portal/bills/{billId}/file` | Open a bill that one sent |  | Download | `procurement.portal.view` |

## Staff

Employees, shifts, attendance, leave and pay.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /societies/{societyId}/workplaces` | Show whose staff the caller has to do with. The society and its clubs, each with what the caller may do there |  | Workplace list | Everybody who is signed in |
| `GET /societies/{societyId}/staff-summary` | Count the staff without names | ?(club_id) | StaffSummary | `hr.summary.view` |
| `GET /societies/{societyId}/employees` | List staff. Supervisors see only the people they lead | ?(club_id), (former), (search) | EmployeeListItem list | `hr.employee.view` |
| `POST /societies/{societyId}/employees` | Add an employee | (club_id), name, (email), (phone), job_title, kind, (department_id), (supervisor_id), days_off, joined_on, (monthly_minor) | Created | `hr.employee.manage` |
| `GET /employees/{employeeId}` | Show an employee |  | Employee | `hr.employee.view` |
| `PATCH /employees/{employeeId}` | Change an employee | name, (email), (phone), job_title, kind, (department_id), (supervisor_id), days_off, joined_on, version |  | `hr.employee.manage` |
| `POST /employees/{employeeId}/end` | Set the last day of an employee. The day after it, their roles, sessions, shifts and leave end. Offices such as treasurer end only if the caller manages members | (left_on), (reason) |  | `hr.employee.manage` |
| `POST /employees/{employeeId}/invite` | Give an employee a login. It shows them their own work |  |  | `hr.employee.manage` |
| `GET /employees/{employeeId}/pay-rates` | Show what an employee earns |  | PayRate list | `hr.payroll.view` |
| `POST /employees/{employeeId}/pay-rates` | Set what an employee earns from a day on. Not one's own | from_on, monthly_minor | Created | `hr.payroll.manage` |
| `POST /employees/{employeeId}/documents` | Note a paper of an employee. Its file follows | kind, title, (expires_on) | Created | `hr.employee.manage` |
| `POST /employee-documents/{documentId}/file` | Add the file of a paper. Only once | file |  | `hr.employee.manage` |
| `GET /employee-documents/{documentId}/file` | Open a paper. The activity log shows who did |  | Download | `hr.employee.manage` |
| `DELETE /employee-documents/{documentId}` | Remove a paper |  |  | `hr.employee.manage` |
| `GET /societies/{societyId}/staff-shifts` | Show who works when. A week from today if no days are named, at most 62 days | ?(club_id), (from), (until) | StaffShift list | `hr.employee.view` |
| `POST /societies/{societyId}/staff-shifts` | Plan the same hours for several people and days. Either all are planned or none | (club_id), employee_ids, days, starts, ends, (place) | PlannedShifts | `hr.roster.manage` |
| `POST /staff-shifts/{shiftId}/cancel` | Cancel a shift |  |  | `hr.roster.manage` |
| `GET /societies/{societyId}/staff-attendance` | Show who is here on a day. Today if no day is named | ?(club_id), (day) | StaffDay list | `hr.attendance.record` |
| `GET /employees/{employeeId}/attendance-events` | Show when an employee came and went. The last 30 days if none are named, at most 62 | ?(from), (until) | EmployeeAttendance | `hr.employee.view` |
| `POST /employees/{employeeId}/attendance-events` | Enter a time for somebody who did not check in. Not one's own. The entry shows who made it | kind, happened_at, note | Created | `hr.attendance.record` |
| `POST /attendance-events/{eventId}/cancel` | Cross out a wrong time. It stays visible, with the reason | reason |  | `hr.attendance.record` |
| `GET /societies/{societyId}/leave-types` | List kinds of leave | ?(club_id) | LeaveType list | `hr.employee.manage` |
| `POST /societies/{societyId}/leave-types` | Add a kind of leave | (club_id), name, (days_per_year), paid | Created | `hr.employee.manage` |
| `PATCH /leave-types/{leaveTypeId}` | Change a kind of leave | name, (days_per_year), paid, status, version |  | `hr.employee.manage` |
| `GET /societies/{societyId}/leave-requests` | List requests for leave. Supervisors see only those of the people they lead | ?(club_id), (waiting), (cursor), (limit) | LeaveRequest list | `hr.leave.approve` |
| `GET /employees/{employeeId}/leave` | Show what leave an employee has and took |  | Leave | `hr.employee.view` |
| `POST /employees/{employeeId}/leave-requests` | Ask for leave for an employee. For people without a login. Someone still approves it | leave_type_id, first_day, last_day, (half_day), (note) | Created | `hr.leave.approve` |
| `POST /leave-requests/{leaveRequestId}/approve` | Approve leave. Not one's own |  |  | `hr.leave.approve` |
| `POST /leave-requests/{leaveRequestId}/decline` | Decline leave | reason |  | `hr.leave.approve` |
| `POST /leave-requests/{leaveRequestId}/cancel` | Cancel leave that was approved | reason |  | `hr.leave.approve` |
| `POST /leave-requests/{leaveRequestId}/withdraw` | Take back one's own request |  |  | `hr.self.use` |
| `GET /societies/{societyId}/payroll-runs` | List the monthly pay. Needs `hr.payroll.view` or `hr.payroll.approve` | ?(club_id) | PayrollRunListItem list | Everybody who is signed in |
| `POST /societies/{societyId}/payroll-runs` | Start the pay for a month. Writes a line for everyone who worked, with their days. Applies no tax or legal rule | (club_id), month | Created | `hr.payroll.manage` |
| `GET /payroll-runs/{payrollRunId}` | Show the pay for a month. Needs `hr.payroll.view`, or `hr.payroll.approve` for the totals alone |  | PayrollRun | Everybody who is signed in |
| `POST /payroll-runs/{payrollRunId}/submit` | Ask someone else to approve the month |  |  | `hr.payroll.manage` |
| `POST /payroll-runs/{payrollRunId}/withdraw` | Take the month back |  |  | `hr.payroll.manage` |
| `POST /payroll-runs/{payrollRunId}/discard` | Give up a month that was not approved. It can be started again |  |  | `hr.payroll.manage` |
| `POST /payroll-runs/{payrollRunId}/approve` | Approve the month. Not by whoever prepared it |  |  | `hr.payroll.approve` |
| `POST /payroll-runs/{payrollRunId}/decline` | Send the month back | reason |  | `hr.payroll.approve` |
| `POST /payroll-runs/{payrollRunId}/entry` | Put an approved month into the books. Approval does this by itself. This is for a month whose entry was discarded or undone, or that was approved before books were kept. Needs the right to read the pay and to write entries in the book. The entry waits until somebody else posts it |  |  | Everybody who is signed in |
| `POST /payroll-runs/{payrollRunId}/pay-out` | Enter that the staff were paid. Proposes the entry for the whole total. It pays nobody. Possible once the entry of what is owed was posted. Needs the right to read the pay and to write entries in the book | paid_on, money_account_id |  | Everybody who is signed in |
| `GET /payroll-runs/{payrollRunId}/export` | Download an approved month as a table. The activity log shows who did |  | text/csv | `hr.payroll.view` |
| `PUT /payroll-records/{payrollRecordId}` | Enter what is added to somebody's pay or taken off. Each with its reason. Not one's own | added_minor, (added_note), deducted_minor, (deducted_note) |  | `hr.payroll.manage` |
| `GET /my-work` | Show one's own work. Shifts, attendance, leave and pay, for each place where the caller works |  | Employment list | `hr.self.view` |
| `POST /my-work/{employeeId}/attendance-events` | Check in or out. The server sets the time | kind | Created | `hr.self.use` |
| `POST /my-work/{employeeId}/leave-requests` | Ask for leave | leave_type_id, first_day, last_day, (half_day), (note) | Created | `hr.self.use` |

## Access

Members and roles.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /iam/roles` | List roles and their permissions |  | Role list | `iam.role.view` |
| `POST /iam/roles` | Put together an own role for this society. It can hold only rights that the caller has for the whole society, and none that decide about access | name, (description), permissions | Created | `iam.role.manage` |
| `PATCH /iam/roles/{roleId}` | Change an own role for everyone who has it | name, description, permissions, version |  | `iam.role.manage` |
| `POST /iam/roles/{roleId}/retire` | Take an own role away from everyone and end it |  |  | `iam.role.manage` |
| `GET /iam/permissions` | List every permission |  | Permission list | `iam.role.view` |
| `GET /iam/memberships` | List members of this workspace | ?(cursor), (limit) | Member list | `iam.membership.view` |
| `POST /iam/memberships` | Invite someone to this workspace. Giving roles at the same time also needs `iam.role.assign` | email, display_name, (roles), (gate_id), (department_id), (club_id) | Created | `iam.membership.manage` |
| `DELETE /iam/memberships/{membershipId}` | Remove a member. Also revokes the roles that depended on the membership |  |  | `iam.membership.manage` |
| `GET /iam/role-assignments` | List who holds which role here | ?(cursor), (limit) | RoleAssignment list | `iam.role.view` |
| `POST /iam/role-assignments` | Give a member a role. The role applies to the active workspace. Nobody can give a role to themselves | user_id, role, (gate_id), (department_id), (club_id), (valid_until) | Created | `iam.role.assign` |
| `DELETE /iam/role-assignments/{assignmentId}` | Take a role away |  |  | `iam.role.assign` |

## Audit

Audit trail.

| Call | What it does | Send | Answer | Who |
|---|---|---|---|---|
| `GET /platform/audit/events` | List platform audit events | ?(cursor), (limit) | AuditEvent list | `platform.audit.view` |
| `GET /audit/events` | List audit events of this workspace | ?(cursor), (limit) | AuditEvent list | `audit.event.view` |
