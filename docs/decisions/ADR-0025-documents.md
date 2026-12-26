# ADR-0025: Documents, virus checks and how long records are kept

**Status:** accepted for Phase 9 (owner approved the readers, the versions, the scanner and the periods). The periods still need a lawyer.

## Documents of a society

- **Whoever adds a document chooses its readers:** everyone, owners and the committee, the committee, or the office. For anyone else
  the document does not exist (404). The readers are worked out when someone looks, from the roles and ownership of that moment.
- **Every version stays.** Readers get the newest one, and only the office opens older ones. A file is never replaced.
- **The link to a file works for one minute** and is made after the permission was checked, as in ADR-0009. Nothing in the bucket is public.
- **Sensitive documents record who opened them.** The office sees the names on the document itself, and readers are told so before they
  open it. The audit trail holds the same.
- A document without a file shows only to the office. Withdrawing needs a reason and can be undone; nothing is deleted.

## Virus checks

- **A file opens only after it was checked.** A trigger queues the check with the row in `documents.files`, so no module can forget it. This
  holds for all uploads: documents, proofs, receipts, papers of vendors and staff.
- **ClamAV on our own server.** No file goes to another company. The worker streams it to `CLAMAV_ADDR`.
- **When the scanner does not answer, files stay closed** and the check is tried again. That is the safe side: nobody gets an unchecked file,
  but nobody gets a new one either. An alert on the age of the outbox shows it.
- A file with a virus stays closed for good, whoever added it is told, and the audit trail names what was found.
- Photos are decoded and written again when they arrive (ADR-0016), so they need no check. Files that we make ourselves neither.
- In production the application refuses to start without `CLAMAV_ADDR`. In development a stand-in finds the harmless text by which scanners are
  tested. `make services-scanner` tests against the real one.

## How long records are kept

- Visits 1 year, incidents and maintenance requests 3 years, accounts 8 years. Each society can change this.
- **Nothing is deleted.** There is no code that does. The screen counts what is older than its period, so that a society sees what a deletion
  would mean. Deleting comes after a lawyer has confirmed the periods, and what must be kept for a dispute.
- Messages, records of former staff, guests of bookings and contacts of former residents have no period yet. They belong to the same question.
