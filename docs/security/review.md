# Security review before the first release

Done on 2026-12-26 by the makers of the software. **An independent company has to test it before the first real customer.**

## What was checked

| Check | How | Result |
|---|---|---|
| Who may do what | Each role on each endpoint, in CI | Agrees with the [list of roles](../architecture/rbac-matrix.md) |
| Customers apart | Each endpoint with IDs of another customer; every table refuses rows of others | Nothing found |
| Nonsense | Six kinds of broken or extreme input to each of over 500 endpoints | One fault: a NUL character in a text was answered with an internal error. Corrected. Six addresses are left out, below |
| Code | Two reviewers read the code, one for sign-in, rights and customers, one for money, gates, files and the web app | No critical or high fault. 5 medium, 12 low: below |
| Known faults in packages and images | `govulncheck`, `pnpm audit`, Trivy | 2 high in Go packages, updated. Several high in tools beside Node.js that the program never uses, removed from the image. 1 high in the base system of the web image (`busybox`), updated |
| Secrets in the source | `gitleaks` over all history | Nothing found |
| Static analysis | `golangci-lint` with `gosec`, ESLint, TypeScript | Nothing open |

Left out of the nonsense: approving and submitting a resolution, approving and discarding a billing run, undoing a payment to a vendor, and reading a contract. The records of that test are incomplete in ways the
application does not produce, such as a payment without its entry in the books, so these six answer with an error there. We read the code of each. Their normal use has tests of its own.

## What was found

| | Fault | Now |
|---|---|---|
| Medium | Before somebody set up two-step verification, a thief with the password could set it up instead, and nobody heard of it | An email when it is set up and when a password changes. The rest is accepted: administrators set it up on the first day |
| Medium | Limits counted each IPv6 address, of which everybody has millions | They count the network |
| Medium | A link on the sign-in page could lead to another website | Refused |
| Medium | A household that registered the helper of another one could replace the helper's gate code | Only the office or supervisor can, once somebody works for several |
| Medium | One person could record an expense of any size and nobody heard of it | Treasurer and president are told above the limit. **The owner decides whether it should wait for approval** |
| Low | A sign-in under way survived a password change | Corrected |
| Low | Made-up password links made the server do expensive work | The link is checked first |
| Low | Who left a management company and came back had the old roles in its societies again | They end for good |
| Low | People whom the company's staff added stayed unnoticed when the company left | The list of people names them |
| Low | One false row could stop the copies of the audit trail, without an alert | Ignored, reported by the check, and an alert |
| Low | Answers of mail servers put addresses into the log | Only their number is kept |
| Low | Refused requests could fill the audit trail | The 1st, 10th, 100th … in an hour is kept |
| Low | Invitations could fill somebody's mailbox | At most 5 a day |
| Low | The treasurer could raise their own limit unseen | The president is told |
| Low | A guard could send entries in the name of a colleague | Marked for the supervisor |
| Low | Uploads used memory before the rights were checked | Checked first where possible; 4 at once for a person, 24 for all |
| Low | Accepted: splitting a purchase, a staff manager ending roles, the name behind a known email address | In the [threat model](../architecture/threat-model.md), "Accepted for now" |

## For the independent testers

Give them: a separate installation with the seed data, one login for each role in two customers, the threat model, and `backend/api/openapi.yaml`. Ask above all for: crossing between customers and
societies; taking over an account, also through account recovery; money recorded twice or without a second person; the gate without internet; files; and what our own staff could do.
Whatever they find that is critical or high is corrected and tested again before anyone real signs in.
