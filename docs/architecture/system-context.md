# System context

```mermaid
flowchart LR
  resident[Residents] --> cos
  guard[Guards] --> cos
  staff[Society, club and maintenance staff] --> cos
  mc[Management companies and resellers] --> cos
  ops[Platform operations] --> cos
  vendor[Vendors] --> cos
  cos[(CommunityOS)]
  cos --> mail[Email provider]
  cos --> push[Push services of the browsers]
  cos -. Provider to be chosen .-> msg[SMS and WhatsApp]
  cos -. Provider to be chosen .-> pay[Payment gateway]
  hw[Readers, barriers and attendance machines] -- signed messages --> cos
```

| Actor | Trust | Notes |
|---|---|---|
| Browser / PWA | Untrusted | Never decides authorization; IDs it sends are only requests |
| Platform staff | Privileged, MFA required | Manage tenants, plans and invoices. They see customer data only if the customer agrees, for some hours, without changing anything |
| External providers | Semi-trusted | Callbacks must be signed and idempotent |
| Gate devices | Untrusted network | They call a restricted gateway, never the database. We never call them. No make is chosen yet |

Solid lines exist after Phase 1. Dotted lines arrive in the phase shown, or once the owner has chosen a provider.
