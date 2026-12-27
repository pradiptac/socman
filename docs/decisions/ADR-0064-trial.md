# ADR-0064: A trial with invented people

**Status:** accepted (owner approved a trial of two weeks with one invented society, 27 December 2026).

Real people need a lawyer, an accountant and a security test first. A few friends with invented names do not, and they find what tests never find.

- **It is the installation of ADR-0032 with a few parts more,** in `infrastructure/trial`. It runs in production mode, with https and all checks. What we learn there holds for the real thing.
- **The data is that of development, the passwords are not.** Those of development are public. `migrate trial` gives each person a password of their own, prints it once and stores only
  its hash. It works only with `TRIAL=yes`, and refuses an installation that has other accounts. It only touches addresses at `example.com`, which belong to nobody.
- **No email leaves it.** All go to a mailbox on the same server, behind a password, so nobody has to rent an email service, and an address that somebody mistyped gets nothing.
  Whoever opens the mailbox can set the password of any invented person. That is why only the owner has it.
- **Each screen says that it is a trial,** in four languages, because people forget it.
- **The apps have IDs and a key of their own.** An ID can never change after its first upload, and the owner has not agreed to one.
- **No name is needed.** A free service (sslip.io) turns the number of the server into an address. It learns which numbers are asked for, and nothing of what people do. A name of one's own works too.

**Consequences.** Nothing moves from a trial to a real installation: its data is thrown away. It has no backups elsewhere and no alerts. CI does not run `make test-trial`, to save minutes; run it
after a change in `infrastructure/trial` or `infrastructure/dedicated`.
