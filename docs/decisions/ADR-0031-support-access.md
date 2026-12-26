# ADR-0031: Support staff look only when the customer agrees

**Status:** accepted for Phase 11 (owner approved)

Platform staff have no route into the data of customers (ADR-0002). Sometimes they have to see what a customer sees.

1. A member of support asks for **one society**, with a reason and a number of hours, 24 at most.
2. The administrators of the account get an email with the reason. One of them agrees or turns it down. A request that nobody answers ends after 7 days.
3. The hours count from the answer. The society then appears among the workspaces of that one person.
4. The customer can end it at any moment, and so can the person. Otherwise it ends by itself.

- **They can only look.** Every request that would change something is refused before anything else is checked, whatever else that person may do there.
- **They get a role of its own,** `support_visitor`, which nobody can be given by hand. It leaves out what staff earn, records of staff, incidents, phone numbers of visitors,
  emergency contacts, and what is in documents.
- **Each look is recorded before the answer goes out.** If it cannot be recorded, there is no answer. The administrator sees the list in plain words, and it is in the audit trail of the
  society.
- Two-step verification is needed, as for all platform staff.
- Someone who belongs to the society already cannot ask. What they do as a member there would otherwise count as support.
- There is no way around it for emergencies. If an account has no active administrator, nobody can agree, and support is told so.

**Consequences.** Support cannot repair anything for a customer. They tell them what to do, or the software is corrected. An account whose last administrator is gone
needs a safe procedure for a new one before go-live (Phase 12), like the loss of two-step verification.
