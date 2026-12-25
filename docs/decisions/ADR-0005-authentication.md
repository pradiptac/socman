# ADR-0005: First-party authentication

**Status:** proposed. §4.1 asks for a careful review of a first-party implementation, so have someone
other than the author review `backend/internal/identity` before production.

**Decision.** First-party sessions built from established parts: Argon2id for passwords, `pquerna/otp`
for TOTP, AES-256-GCM for stored secrets, and random opaque tokens. No JWTs.

- Access token: 256 random bits, 10 minutes, stored only as a SHA-256 hash.
- Refresh token: single use, with a session limit of 30 days. Replay revokes the session.
- Two browser tabs may refresh together. Replay within 10 seconds is refused without revoking, and the
  client retries with the cookies the other tab received.
- Tokens travel only in `HttpOnly`, `SameSite` cookies.

**Why opaque tokens.** Revocation, suspension and role changes take effect on the next request. The
cost is one indexed read per request.

**Later.** `identity.credentials` already allows external OIDC. A bearer transport for the Expo app can
be added without changing the session model.
