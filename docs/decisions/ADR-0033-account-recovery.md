# ADR-0033: Two of our staff let somebody back in

**Status:** accepted for Phase 12 (owner approved)

Two situations have no way out for the customer: somebody lost their phone and their recovery codes, or an account has no administrator any more.

1. A member of support checks who it is and writes down **how** they checked, and asks.
2. The person, and every administrator that the account still has, gets an email at once. They can object before anything happens.
3. **Another** member of operations or a super admin approves. Nobody can approve what they asked for, in the service and in the database, and nobody can ask for themselves.
4. Lost second step: the old one, the recovery codes and the password stop working, and every session ends. A link to choose a new password goes to the mailbox of the person, who then sets up a new second step. So
   whoever deceived us still needs the mailbox. We never set or see a password.
5. No administrator: the named person becomes administrator. If the account still has one, that one has three days to answer first.

- If somebody signed in with their second step after the request was made, approving is refused: they did not need it, so somebody else may have asked.
- A request that nobody answers ends by itself.
- Everything is in our audit trail and in that of the customer.

**Consequences.** The weak point is the check in step 1, which software cannot do. The [runbook](../runbooks/account-recovery.md) says what counts. With fewer than two people in
operations nobody can be let back in.
