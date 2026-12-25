# Threat model

Scope: Phase 1. Extend it in each phase. "Tested" names where the control is proved.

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
| Secrets in logs or queues | Log redaction; queue carries event IDs only; tokens are created at send time | unit and `tests/worker_test.go` |

## Accepted for now

- Anyone with a database owner login can alter audit rows. Off-site audit export is planned for Phase 12.
- A targeted attacker can lock one account for 15 minutes by failing often enough from many addresses.
- Passwords are not checked against a breach list. Planned for Phase 12.
- Nobody can reset another person's two-step verification. Someone who loses both phone and recovery codes
  needs a database operator. A safe procedure is needed before go-live (Phase 12 at the latest).
- Support staff have no route into customer data. The approved, time-limited route is Phase 11.
