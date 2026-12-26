# Load test

Repeat it before the first customer at the chosen provider, and after every large change:

```sh
make build services test-load        # first time: 5 minutes and 7 GB for the data
bash backend/tools/loadtest/test.sh run -people 1000 -for 10m
```

## What it does

`fill` makes 200 societies in 40 accounts with 50,000 units, 550,000 bills, 1.2 million visits and 3.1 million lines in the books. `run` lets people sign in and use the app as
they do in the evening: residents open the app, look at bills and visitors and invite somebody, guards check codes and let people in, offices look at lists and record payments, accountants prepare
bills. Each reads for some seconds between two screens. Every payment is sent three times, as a phone does with a bad connection. At the end it checks that each was recorded once and that the books agree.

## Result of 2026-12-26

One machine with 4 processors and 15 GB, which ran everything at once: PostgreSQL, Redis, one api, one worker, and the test itself. Production has more, and spreads it.

| People | For | Answers a second | Half within | 95 of 100 within | 99 of 100 within | Failed |
|---|---|---|---|---|---|---|
| 1,000 | 30 seconds | 429 | 36 ms | 137 ms | 193 ms | 0 |

Payments recorded twice: 0. Lost: 0. Entries that do not agree: 0.

## How it got there

At first the same test stood still: every request waited until it was cut off after 30 seconds. What was wrong, in the order of its effect:

| Cause | Change |
|---|---|
| "Which units is this person linked to?" was worked out for everybody, then searched | Views and functions start from one person or unit (`000021_faster_lookups`) |
| The rule that keeps customers apart was worked out for each row | Once for each query |
| PostgreSQL spent more time planning than running, because of those rules and views | Functions and transactions that keep their plans |
| Lists were sorted from the beginning each time | Indexes in the order of the lists |
| 20 connections for each program fought for 4 processors | 12, and no parallel workers for a single query |

## Limits

- The slowest screens are reports and the audit trail. The aim does not count them; they stay below 10 seconds.
- Files, emails and the virus scanner were not under load.
- Growing beyond this: first more copies of the api, then a larger database. One database was tested, no copies for reading.
