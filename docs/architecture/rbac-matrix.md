# Roles and permissions

Roles, permissions and the links between them are rows in `iam.*`, seeded by migration. The database
is authoritative; read the live registry from `GET /api/v1/iam/roles` and `/iam/permissions`.

## How a decision is made

A request is allowed only if every step passes:

1. The session is live and the user active.
2. The resource is inside the session's tenant and society.
3. The tenant and society are not suspended, or the action only reads.
4. No deny policy matches.
5. Some assignment grants the permission, its scope covers the resource, its dates are current, its
   membership is active, and its access condition holds. If its role requires MFA, it counts only in
   an MFA-verified session.

| Access | Meaning | Blueprint wording it covers |
|---|---|---|
| `any` | Everything in the scope | F, V, "Facility scope", "Member scope" |
| `own` | Only records the user owns | "Own", "Own bills", "Own report" |
| `assigned` | Only records assigned to the user | "Assigned", "Own shift" |

"Limited" and "Gate-minimum" describe hidden fields, not hidden rows. They become narrower response
shapes in the phase that builds the screen.

## Scopes

Platform, tenant, society, department, building, unit, gate, club, facility, assigned resource.
A wider scope covers a narrower one, with two exceptions:

- **Platform scope covers only `platform.*` permissions.** Platform staff cannot read customer data.
- **Tenant and society scopes stop at a club's edge**, unless the permission is marked
  `inherits_to_club`. This keeps a society treasurer out of club books. Only oversight permissions are
  marked: `club.membership.view` and `club.booking.view`.

## Decisions taken on the §6.3 matrix (please confirm)

| Cell | Blueprint | Seeded |
|---|---|---|
| Society admin, society accounting | "Configured" | No access; grant the accountant role explicitly |
| Society admin, club accounting | "No default" | No access |
| President and treasurer, procurement approval | "A if policy" / "A financial" | `procurement.purchase_order.approve`; thresholds in Phase 8 |
| Guard, resident directory | "Gate-minimum" | No access until the masked view exists (Phase 4) |

Roles from §3 without a seeded template are added with the module that gives them something to do.

## MFA

Required for: all platform roles, tenant admin, society admin, treasurer, accountant, club accountant.
