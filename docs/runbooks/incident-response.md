# Something serious happened

A person got at data that is not theirs, a login or key was stolen, money was recorded wrongly on a large scale, or the system is down and nobody knows why.

**Two names stand here before the first customer: who leads, and who takes over if that person is not there.** They are the two who get the alerts.

| | Example | Begin |
|---|---|---|
| **Serious** | Data seen by strangers; a stolen administrator or key; gates do not work anywhere | At once, day and night |
| **Medium** | One customer cannot work; messages do not go out | Within an hour, in the daytime |
| **Small** | One screen is wrong, with a way around it | Next working day |

## The first hour

1. **One person leads** and writes down the time of each step. Everybody else does what that person says.
2. **Stop it, and keep the traces.** Do not delete anything and do not reinstall. First:

   | It is about | Do |
   |---|---|
   | One person's login | The customer's administrator removes the person under People. They are out at once |
   | One of our staff | A super admin removes them. Change every password and key they knew |
   | A device at a gate | Devices, remove. The guard carries on by hand |
   | A whole customer account | Suspend it. Gates go on working |
   | All of it | Stop the edge. Nobody gets in, nothing is lost. Guards carry on with devices that were prepared |

3. **Save the evidence:** logs of api, worker and edge from the day before on, a backup of the database, and `migrate audit-check`, which says whether somebody changed the audit trail.
4. **Find out how far it went.** The audit trail shows who did what and when. In the log, search for the `request_id` or the person's ID. Support visits are listed in the account.
5. Correct the cause. If a release caused it: [go back](rollback.md).

## A key was stolen

| Key | Do | It costs |
|---|---|---|
| `DATABASE_URL`, `MIGRATION_DATABASE_URL` | New password for that login, restart | Nothing |
| Storage | New key, delete the old one | Links that are open stop working |
| `SMTP_*` | New password at the email company | Nothing |
| `AUDIT_S3_*` | New key. The files stay locked | Nothing |
| `BACKUP_KEY` | New key for new backups. The old ones can be read by the thief if they have the files | Old backups have to be moved or deleted |
| `ENCRYPTION_KEY` | **Think first.** It protects second steps, gate codes, phone numbers and bank accounts of vendors | Everyone sets up the second step again, guards, devices and cards too: see [deployment](../operations/deployment.md) |

## Tell people

- **Customers whose data it concerns** hear it from us, soon and in plain words: what happened, whose data, what we did, what they should do. Do not wait until everything is known.
- **The law:** the Digital Personal Data Protection Act asks for messages to the Data Protection Board and to the people concerned, and CERT-In has short deadlines for security incidents. **A lawyer has to
  put the exact deadlines, forms and addresses here before the first customer.** This page does not replace that advice.
- One person speaks. Nobody guesses about causes or about who is to blame.

## Afterwards

Within a week the people involved write one page: what happened when, why, why nobody noticed earlier, and what changes. Each change has a name and a date. A fault in the software gets a test.
