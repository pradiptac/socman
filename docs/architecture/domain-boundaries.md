# Domain boundaries

Each module owns its tables. Another module reads them through the owner's Go service, not its SQL.
"Owner" is the accountable role; assign a named person as the team forms.

| Domain | Go package | PostgreSQL schema | Owner | Phase |
|---|---|---|---|---|
| Tenancy | `tenancy` | `platform` | Platform | 1 |
| Identity | `identity` | `identity` | Platform security | 1 |
| Authorization | `authorization` | `iam` | Platform security | 1 |
| Audit | `audit` | `audit` | Platform security | 1 |
| Outbox, idempotency | `platform/*` | `integrations` | Platform | 1 |
| Governance, property, residents | `organization`, `property`, `resident` | same names | Society | 2 |
| Approvals (shared component) | `approval` | `organization` | Society | 2 |
| Files (storage adapter) | `document` | `documents` | Platform | 2, 9 |
| Notifications | `notification` | `communications` | Platform | 3, 9 |
| Gate, visitors, deliveries | `security` | `security` | Security operations | 4 |
| Maintenance, assets | `maintenance` | `maintenance` | Facilities | 5 |
| Accounting, billing | `accounting`, `finance` | `finance` | Finance | 6 |
| Club | `club` | `club` | Club | 7 |
| Shared places | `amenity` | `amenity` | Community | 17 |
| Polls | `poll` | `poll` | Society | 18 |
| Adverts, pets | `community` | `community` | Community | 19 |
| Procurement, HR | `procurement`, `hr` | same names | Business operations | 8 |
| Reporting | `reporting` | `reporting` | Platform | 9 |
| Device integrations | `integration` | `integrations` | Platform | 10 |
| Plans, usage, our invoices | `subscription` | `platform` | Platform | 11 |
| Visits of support staff | `support` | `platform` | Platform | 11 |
| Separate installations | `installation` | `platform` | Platform operations | 11 |
| Letting people back in | `recovery` | `platform` | Platform operations | 12 |
| Copy of the audit trail | `auditcopy` | `audit` | Platform operations | 12 |
| Whether the records add up | `datacheck` | none | Platform operations | 12 |

## Rules

1. Only `accounting` writes journals. Other domains ask it to post, inside the same transaction, and
   pass a source type and source ID.
2. `club` never reads society books, and `finance` never reads club books, except through an
   explicit settlement record.
3. A module publishes facts through the outbox. It does not call another module's worker.
4. Ownership and occupancy are dated relationships. They are never stored as roles.
5. `organization`, `property` and `resident` describe one society together and may join each other's tables when they
   read. Each still writes only its own. `security` may read units and `property.unit_hosts`, the view of who answers for a
   unit today, and so may `maintenance`; `iam` may read the name of a gate or a department, and whether it exists, for roles that
   belong to one. `organization` owns departments and reads from `iam` who works in them.
6. `finance` may read units, and `property.unit_owners`, the view of who owns a unit today. It gets an approval and stores a
   receipt through the services of `approval` and `document`. `accounting` and `finance` share one schema: `accounting`
   owns books, accounts, months, entries and bank comparisons, `finance` the rest.
7. `club` may read residents, units and `property.current_links`, the view of who is linked to a unit today. Its bills are its
   own, and it posts them through `accounting`, which names the club that a book belongs to.
8. `procurement` works for one book, that of the society or of a club, and posts through `accounting`. What arrives for the store it hands to
   `maintenance`, which owns the stock. `finance` may read `procurement.commitments`, what is ordered and not billed yet, for the budget.
9. `hr` may read who has a login and which roles a person holds, and ends them through `authorization` when someone leaves. `iam` reads
   `procurement.current_contacts` and `hr.current_staff`, the views of who works for a vendor or here today.
10. Whoever changes something says so with `notification.Announce`. Only `notification` decides who is told and how, and in which words.
11. `reporting` may read the tables of every module, and writes only its own. No module reads from `reporting`.
12. `integration` talks to devices and knows no rules. It hands what a reader noticed to `security` and what an attendance machine noticed to `hr`, each of which
    decides and writes in the same transaction. `security` asks `integration` to open a barrier. Only `internal/integration/adapter` knows a make of device.
13. `property` owns parking places. `security` reads them and says which visitor stands there. For an alarm `security` may read the emergency contacts of `resident`, and nothing else does.
14. A file belongs to the module that stores it, through `document`. Only `document` hands out links, after the virus check.
14. `subscription` counts units and knows nothing else about a society. It never posts to `accounting`, whose books belong to customers. No other
   module asks for a plan: `authorization` answers what an account may use, and background work asks it the same.
15. `recovery` resets a second step through `identity` and names an administrator through `authorization`. It never touches a password.
16. `intake` reads lists and hands them over: people, units and vehicles in one transaction with the rules of their modules, dues to `finance` as a billing run. It has no tables of its own.
17. `property` records a move and knows nothing of money. The worker hands the event to `finance`, which prepares the charge.
18. `amenity` never writes to the books and `finance` never writes to bookings. `finance` reads the view `amenity.charges`, and `amenity` reads the views
    `finance.billed_bookings`, `finance.booking_deposits` and `finance.late_units`. `club` and `amenity` do not know each other.
19. `maintenance` learns who is away from the view `hr.on_leave`, which names no reason.
20. `poll` reads who belongs to a group from the view `organization.group_people`, and who owns or lives in a unit from the views of `property`. Groups belong to `organization`.
21. `community` reads homes and people from the views of `property`, and nothing depends on it. Ratings of helpers belong to `security`, which knows their visits.
22. `auditcopy` and `datacheck` read across customers and change no business data. `datacheck` runs only from the command line.
