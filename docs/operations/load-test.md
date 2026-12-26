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

**This machine meets the target with 750 people and misses it with 1,000.** The target is 95 of 100 ordinary answers within 500 ms and 99 of 100 within 1.5 s.

| People | For | Answers a second | Half within | 95 of 100 within | 99 of 100 within | Failed | Target |
|---|---|---|---|---|---|---|---|
| 750 | 10 minutes | 335 | 19 ms | 78 ms | 153 ms | 0 of 201,028 | Met |
| 1,000 | 10 minutes | 422 | 236 ms | 1.16 s | 1.61 s | 0 of 253,015 | Missed |
| 1,000 | 30 seconds | 429 | 36 ms | 137 ms | 193 ms | 0 | Met, but too short to count |
| 1,500 | 30 seconds | 505 | 2.08 s | 2.92 s | 3.14 s | 0 | Missed |
| 2,000 | 30 seconds | 532 | 4.90 s | 6.10 s | 7.01 s | 0 | Missed |

The machine can give about 500 answers a second, and 1,000 people ask for 420 of them. So near its limit every short rush makes a queue. For 1,000 people, production needs more processors than this,
and the run has to be repeated there. Too many people make it slow; nothing failed.

In all these runs no payment was recorded twice, none was lost, and the books agreed.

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
