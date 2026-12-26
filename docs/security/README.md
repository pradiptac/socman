# Security

- What can go wrong and what stands against it, with the test for each: [threat model](../architecture/threat-model.md)
- Who may do what: [roles](../architecture/rbac-matrix.md)
- Personal data: [privacy](privacy.md)
- What was checked before the release: [review](review.md)
- When something happens: [incident response](../runbooks/incident-response.md)

## In short

| Part | How |
|---|---|
| Customers apart | Every query runs for one customer. The database itself refuses the rows of others, even if the program forgets to ask |
| Sign-in | Argon2id; stolen and obvious passwords are refused; two-step verification for everyone with power over money, people or settings; five failures, then waiting |
| Sessions | In cookies that scripts cannot read. A renewal works once; using it twice ends the session. Every request asks the database, so taking a role away counts at once |
| Rights | Named for each endpoint, and checked again on the record. What someone may not reach does not exist for them |
| Money | Posted entries cannot be changed by the program or by its login to the database |
| Files | Checked for viruses, only by links that end after a minute, always as a download |
| Devices | Each has its own key and signs each message |
| Secrets | Only in the settings of the server. Phone numbers of visitors, second steps, and bank accounts of vendors are encrypted with a key that is not in the database |
| Audit | Every change, with who and when. A daily copy that nobody can change |

## In CI, when a phase is finished and for every pull request

Tests for each role on each endpoint, for each endpoint with IDs of another customer, and for nonsense on each endpoint; static analysis (`golangci-lint` with `gosec`); known faults in Go packages
(`govulncheck`), npm packages (`pnpm audit`) and images (Trivy); secrets in the source (`gitleaks`, all history).

## Reporting a fault

An address for reports, such as `security@…`, has to stand here and on the website before the first real customer. Whoever reports in good faith gets an answer within three working days and no lawyers.
