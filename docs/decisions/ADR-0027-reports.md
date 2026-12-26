# ADR-0027: Reports and files

**Status:** accepted for Phase 9 (owner approved the nine reports, and a link instead of an attachment)

- **`reporting` only reads.** It may read the tables of other modules, writes none of them, and keeps no copies of their numbers. A report is worked out
  when someone looks, so it cannot differ from the records.
- **A report asks for the permission of the screens with the same data.** One function decides for the list, the table, the file and the monthly
  message. A new report needs one line there, and cannot miss a check.
- **A file about money needs `finance.report.export` as well**, or the same for the club. Whoever may only read, reads.
- **The worker checks again** before it writes a file, and the API once more before it hands out the link. Someone who lost a role gets neither.
- A file is written in the background, belongs to whoever asked for it, and is deleted after 7 days. That it existed, and each time it was opened, stays in the
  audit trail.
- **CSV that Excel opens.** Texts that would run as a formula are neutralised as in the accounts. A separate Excel format would add a library
  and nothing that the reader needs.
- **The monthly message is a link.** It comes at 8:00 on the first, holds nothing of the report, and stops by itself when the person may no longer see it.
- Reports about money are for one book. Society and clubs are never added up (ADR-0003).
- At most 366 days at a time. When reports get slow, they can read from a replica; nothing else would have to change.

The statements of the accounts, which lead to the entries behind them, stay with the accounts.
