# ADR-0004: Deployment model

**Status:** accepted

Shared SaaS and dedicated customers run the same images and the same migration lineage. They differ
only in environment variables. There are no customer branches or forks.

**Consequences.** Customer differences must be configuration or entitlements. Hosting region, key
management service and backup tiers are still open, and are needed before the first production
deployment rather than before development.
