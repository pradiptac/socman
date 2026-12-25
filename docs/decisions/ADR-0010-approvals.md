# ADR-0010: Approvals

**Status:** accepted for Phase 2

One component, `internal/approval`, keeps every request that waits for a decision: who asked, which permission
decides, who decided, when and why. Today it serves ownership and resolutions; purchase orders and leave will use it.

- **The module that asks owns the outcome.** Deciding goes through its own endpoint, such as
  `/resolutions/{id}/approve`, which closes the request and changes the record in one transaction. A generic
  "approve" endpoint would have to know every module.
- **`GET /approvals` is one inbox** for all kinds. It lists only what the reader has the permission to decide.
- **Whoever asks does not decide**, unless the kind allows it. Resolutions do not; the database checks it as well.
  Ownership does (ADR-0008).
- **One open request per subject.** After a refusal a new one is opened, and the old one stays as history.

Several approvers in sequence and limits by amount come with procurement in Phase 8, when there are real rules
to model.
