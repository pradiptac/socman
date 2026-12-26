# ADR-0044: Roles a society makes itself

**Status:** accepted. The fixed roles stay as they are.

- **Nobody can give more than they have.** Whoever adds a permission to a role must hold it for the whole society at that
  moment. What is in the role already may stay, or be taken out. A society admin has no access to the accounts, and so cannot put it into a role.
- **Some permissions are never in an own role:** giving access (`iam.*`, `society.management.manage`), those of the platform
  and the account. Those that come from a home, a gate or a vendor cannot be held for a whole society, so they are out too.
- **An own role belongs to one society** and is given there only. It needs two-step verification as soon as one of its
  permissions does.
- **A change counts at once** for everyone who has the role. A role that ends takes its permissions away from all of them; the
  record of who had it stays.
- Every change is in the audit trail with the permissions before and after. At most 50 roles for a society.
- In the database, row security keeps own roles apart by customer, and the program cannot change what a fixed role may do.
