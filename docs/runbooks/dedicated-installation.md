# The system of one customer

Everything happens in `infrastructure/dedicated` on the server of that customer. `make test-dedicated` tries all of it on your machine first.
Why it is built like this: [ADR-0032](../decisions/ADR-0032-separate-installations.md).

## Before you start

- A Linux server with Docker, `gpg`, `curl` and `openssl`, 4 GB of memory (the virus scanner alone takes 1.5) and an encrypted disk. Only ports 80 and 443 are open.
- Two names that lead to it: the address of the customer, and `files.` in front of it.
- An email server with TLS.
- A folder for backups that lies **on another machine**, mounted here.
- The images of a release, in a registry that this server can read: `make images RELEASE=0.11.0`, then tag and push them.

## Set up

1. Copy the folder `infrastructure` of that release to the server, and run `dedicated/provision.sh`. It makes `.env`.
2. Fill in what stands above the secrets, and run it again: `./provision.sh you@example.com "Your Name"`. It makes the secrets, the database and the parts, starts everything, and
   invites you.
3. **Copy `BACKUP_KEY` and `ENCRYPTION_KEY` into the password store of the company.** Without the first no backup opens. Without the second two-step verification, gate codes, cards and connected
   devices are lost (see [deployment](../operations/deployment.md)).
4. Backups each night: `0 2 * * * cd /opt/communityos/infrastructure/dedicated && ./backup.sh` in the crontab of the owner of the folder. Make sure that someone hears when it fails.
5. In the shared installation: Installations, Add installation, then Enter a release with what `health.sh` shows.
6. Sign in, and create the account of the customer there.

To change what the agreement includes, change `MODULES` in `.env` and run `provision.sh` again. Data of a part that goes can still be read.

## Upgrade

1. `./upgrade.sh 0.12.0`. It fetches the images, makes a backup, tries it, changes the database and starts the new release. People can work until the last step.
2. Enter the release under Installations.

**Once, with the release that brings migration 34:** the database starts anew at the beginning of the upgrade, for some seconds, because it gets more memory. Do it in a quiet hour.

If something fails before the last step, the old release still runs. If the new one does not work: put the old release back into `.env` and run
`docker compose -f compose.yml up -d`. The database stays as it is, because each release works with the database of the next one. If the release changed `infrastructure` too, its notes say so.

## Back up

`./backup.sh` makes one encrypted file with the database and all files, tries it, and deletes those that are older than agreed. It works while people work. The keys are not in it.

If the trial fails, the last good backups stay and the new one is kept as `….incomplete`. "Files are missing in it" means that the storage has lost files that the records know: find them in an older backup.

## Restore

- **To try one, four times a year and with someone watching:** `./restore.sh --try FILE`. It opens it in a database without a network, counts, looks for each file, and throws it away.
- **After an accident:** `./restore.sh --replace FILE`. **Everything that came after that backup is gone.** Make a backup of what is there first, if it still works. Tell the customer from
  when the records are: guards and accountants have to enter the time between again.
- **On a new server:** set it up with the `.env` of the old one, or with the two keys from the password store, and then restore. The release has to be the one of the backup or a later one.

After a restore, emails and messages that waited at that time go out, once.

## Check

`./health.sh` changes nothing and fails if something is wrong.

| It says | Look at |
|---|---|
| `sign-in page: 000` | `docker compose -f compose.yml logs edge`: the certificate, the name, or port 80 is closed |
| `api: no answer` | `logs api`. It names each setting that is wrong |
| `worker: no answer` | Redis, then [outbox](outbox.md) |
| `files are private: 200` | **Close port 443 at once.** The storage hands files to strangers |
| `virus scanner: starting` | It loads for some minutes after a start. Until then new files stay closed |
| `database version` | An upgrade stopped half-way: [migrations](migrations.md) |
| `there is no backup from the last two days` | The mounted folder, and the crontab |

## The end

Make a last backup and give the customer what the contract says. Set the installation to "No longer runs". `docker compose -f compose.yml down -v` deletes everything on the server, so a second person checks
the backup before.
