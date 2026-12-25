# ADR-0011: Management links

**Status:** accepted for Phase 2 (owner approved question 2 of the blueprint review)

A society with its own account can hire a management company, and part from it, without moving a single row.

1. The society offers access, using the code of the company's account.
2. The company accepts, then sends its own people, each with a role in the society.
3. Either side ends the link, at any time and with a reason. The people lose access at once.

- **The data always belongs to the society's account.** The company sees nothing in its own workspace but the link
  and its people. Those people switch into the society like any other member.
- **A linked membership counts only while** the link is active *and* the person still belongs to the company.
  Someone who leaves the company leaves its societies too.
- **Both audit trails record each step.**
- **It crosses tenants**, so it runs in system transactions, all of them in `tenancy/management.go`. Every function
  there checks which side of the link the caller is on.

A company that owns the account of its societies needs no link. If it works under several names, those are
*companies* (`platform.organizations`) inside the account, and only a label.
