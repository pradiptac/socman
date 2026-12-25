# ADR-0009: File storage

**Status:** accepted for Phase 2 (moved here from Phase 9, see P2 in the blueprint review)

- **Any storage that speaks the S3 protocol**, with a private bucket. No provider is chosen by this decision.
- **Uploads pass through the API**, which checks permission, size (10 MB) and the real content: PDF, JPEG or PNG.
  The name and type that the browser claims are not trusted.
- **Downloads use a signed link** that works for one minute, always as an attachment. The browser fetches the file
  from the storage, so its address must be reachable from outside (`S3_PUBLIC_ENDPOINT`).
- **Each link to a proof of ownership is audited**, because it may show identity papers. Only
  `property.ownership.verify` can ask for one.
- **The row in `documents.files` is written after the upload.** If that fails, unreachable bytes stay behind. They cost
  space and reveal nothing. The opposite order could lose a document that the database says exists.

Not there yet: virus scanning, retention and versions (Phase 9). Until then, treat a downloaded file like an email
attachment from a stranger.
