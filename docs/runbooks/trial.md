# The trial

Two weeks, you and 3 to 5 people you trust, on your own Android phones. One invented society, Lakeview Residency. **No real names, no real money.** Why it is built like this:
[ADR-0064](../decisions/ADR-0064-trial.md).

## Set it up

You need a payment card and a computer with a browser. A server costs about 24 US dollars a month, and less if you delete it after two weeks (DigitalOcean, read on 27 December 2026; tax may come on top).

1. **Rent the server.** At DigitalOcean: Create, Droplets. Region **Bangalore**, system **Ubuntu 24.04**, Basic, Regular, **4 GB memory with 2 processors**, a long password. Any other provider in India with
   Ubuntu 24.04, 4 GB of memory and 80 GB of disk works too. Ports 80 and 443 have to be open; at DigitalOcean they are.
2. **Open its Console** (the button on the page of the server), and paste this line:

   ```
   curl -fsSL https://raw.githubusercontent.com/pradiptac/socman/main/infrastructure/trial/start.sh | bash
   ```

   It takes a while, because it builds everything. If the window closes, paste the line again: it goes on where it was. At the end it shows the address of the trial.
3. **Show the passwords** with `cat /opt/communityos/infrastructure/trial/logins.txt`, and copy them to a safe place. **Never send them to a chat with an assistant, a group or a public page.**
4. **Open the address** on your phone and sign in as `host@example.com`. An orange strip at the top says that it is a trial.
5. **Tell Claude the address**, without any password. Two app files come back, for residents and for the gate.

With a name of your own, for example `trial.example.com`: let it, `files.` and `mail.` in front of it lead to the number of the server, and write `| bash -s trial.example.com` at the end of the line.

## Install the app

1. Send the file to the phone and open it. Android asks whether this source may install apps: allow it, and take it back afterwards.
2. Google may warn, because it does not know the app. "More details", then "Install anyway".
3. Turn on messages when the app asks.

**Without a project at Firebase the app does not ring while it is closed.** For the trial there are two ways: use the page in Chrome (menu, "Add to home screen") and turn on messages there, which rings; or open a
free Firebase project and give its file, as in [apps](../operations/apps.md).

## Who plays whom

Everybody gets the lines of their own part, and no others. Passwords are in `logins.txt`.

| Person | Part | Signs in as | Phone or computer |
|---|---|---|---|
| 1, you | The office | `lakeview.admin@example.com` | Computer |
| 2 | An owner who lives there | `host@example.com` | Phone |
| 3 | The guard at the main gate | `guard@example.com` | Phone, app for the gate |
| 4 | Repairs: who gives out the work, and who does it | `plumbing@example.com`, `technician@example.com` | Phone |
| 5 | Money: who prepares, and who approves | `accountant@example.com`, `treasurer@example.com` | Computer |
| 6 | A tenant, in Hindi, Kannada or Marathi | `resident@example.com` | Phone |

With four people, 2 also plays 6, and 1 also plays 5. The office, the treasurer and others with power need an authenticator app on their phone (Google Authenticator or any other) for the second step.

You also have the **mailbox**: every email of the trial is there. Its address and password stand at the top of `logins.txt`. Give it to nobody: with it one can become anybody.

## What to try

**First week: the days of a society**

| Day | Try | It is right when |
|---|---|---|
| 1 | Everybody signs in, finds their way, changes the language | Nobody needs help |
| 2 | 2 invites a visitor and sends the code to 3. 3 starts a shift, scans it, lets them in and out | It takes less than half a minute at the gate |
| 3 | 3 enters a visitor without a code. 2 answers on the phone, once yes and once no | The question comes at once |
| 4 | 1 signs in once on the phone of 3 as `supervisor@example.com`: Gates, "Use this device here". Then 3 starts the shift, turns off Wi-Fi and mobile data, checks a code, and turns them on again | The entry is there afterwards |
| 5 | 2 or 6 reports a leaking tap with a photo. 4 gives it out, does it, and 2 says how it was | Each hears what happened, without asking |
| 6 | Parcel; furniture that leaves with a pass; household help | The guard finds everything alone |
| 7 | 2 raises an alarm, after telling everybody. 3 answers it | 3 hears it with the phone in the pocket. **The app calls no police** |

**Second week: office and money**

| Day | Try | It is right when |
|---|---|---|
| 8 | 1 writes a notice for one building only | Only those people get it |
| 9 | 5 prepares the bills, approves them with the other login, and records a payment. 2 looks at the bill | The sums are what you expect |
| 10 | 5 brings in an expense with a receipt; 1 looks at the statements | You would trust them |
| 11 | 2 books the hall. 1 confirms, and then cancels it | The price is what 2 saw |
| 12 | 1 starts a poll; 2 and 6 answer | It is clear who can see what |
| 13 | 2 sells something; 6 writes to them; one reports the other | 1 sees the report and nothing else |
| 13 | 1 allows the work that waits under "Renovation work", and adds a task from a meeting. The guard ticks a worker in | Nobody had to explain it |
| 14 | Talk for an hour: what was missing, what was too much? | |

Try to break it, too: wrong codes, two people at the same time, the back button, no internet.

## Write down what you find

At the end of every screen is **Report a problem**. Press it where it happened, and write:

- what you did, and what you expected. *Example: I typed 201 and did not find flat B-201.*
- how bad it is: it stops me, it annoys me, or it is an idea.

A picture of the screen helps. If an error shows a number at its end, write it down: with it we find the cause. The screen and the time go along by themselves.
Person 1 finds all of them under **Reported problems**, answers what an answer solves, and presses **Pass on** for the rest.

The button itself does not work? Then write to person 1.

**Stop at once and tell us if** somebody sees what is not theirs, or a sum is wrong.

## While it runs

All of it in the Console of the server:

| What | How |
|---|---|
| Bring it up to date | The line from above again. Data and passwords stay |
| Is everything well? | `cd /opt/communityos/infrastructure/dedicated && ./health.sh` |
| It stopped after a restart of the server | It starts by itself. Wait five minutes, then the line from above |
| The address does not open, "certificate" | Ports 80 and 443, then the line from above. The free address is shared by many; if it goes on, use a name of your own |
| New passwords for everybody | `cd /opt/communityos/infrastructure/trial && rm logins.txt && ./setup.sh` |
| Begin again with fresh data | Delete the server, and set up a new one. It gets another address, so the apps have to be built again |

## The end

1. Print **Reported problems**, without the tick at "Only those that wait", or save it as PDF. Delete the app from the phones.
2. **Delete the server** at the provider ("Destroy", with its disk). Turning it off is not enough: it goes on costing money. Nothing else is left.
3. We go through the reports together: what is mended first, and what comes before [real people](../operations/release-readiness.md).
