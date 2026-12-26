# ADR-0032: The system of one customer

**Status:** accepted for Phase 11 (owner approved). It carries out ADR-0004.

A customer who asks and pays for it gets a server, database, file storage and keys of their own.

- **The same images.** `make images RELEASE=…` builds a release once. The shared installation and all others start it, with other settings. There is no branch, no fork
  and no other migration.
- **The release says what it is.** Its name is written into the program when it is built. `migrate manifest` and the screen Installations show release, database version, kind and
  parts of an installation.
- **What it includes is a setting of the installation,** `migrate dedicate -modules …`, and not a plan. It has no trials and no invoices of ours. Only the login that owns the
  schema can change it; the application can only read it. An installation that has accounts already cannot be turned into one.
- **Our staff do each step, with scripts that are tested.** `infrastructure/dedicated` holds them: set up, upgrade, back up, restore, check. CI runs all of them against real
  containers. The [runbook](../runbooks/dedicated-installation.md) says when to use which.
- **An upgrade starts with a backup that was tried.** The script opens it in a database that is thrown away, and goes on only if everything is there.
- **We keep a list, not a connection.** Under Installations stands who has which release, in which region, and how long backups are kept, which our staff enter. The shared installation
  holds no keys to the others.

| What a customer can have of their own | How |
|---|---|
| Web address, and one for files | `DOMAIN`. The certificate comes by itself |
| Sender of emails | `SMTP_ADDR`, `MAIL_FROM` |
| Period for backups, region, time of upgrades | The settings of the installation, and where its server stands |
| Name and logo in the app | Not yet. It says CommunityOS everywhere |

**Consequences.** One server holds everything, so if it fails the system stands still until it is restored. Whoever needs more needs a managed database and a second server, which the same images
work with. Each installation has to be watched and upgraded by itself. That is why it costs extra.
