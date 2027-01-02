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

## Result of 2027-01-02

One machine with 4 processors and 15 GB, which ran everything at once: PostgreSQL, Redis, one api, one worker, and the test itself. Production has more, and spreads it.

**This machine now meets the target with 1,000 people.** The target is 95 of 100 ordinary answers within 500 ms and 99 of 100 within 1.5 s.

| People | For | Answers a second | Half within | 95 of 100 within | 99 of 100 within | Failed | Target |
|---|---|---|---|---|---|---|---|
| 1,000 before the changes | 10 minutes | 422 | 236 ms | 1.16 s | 1.61 s | 0 of 253,015 | Missed |
| **1,000 now** | 10 minutes | 443 | 32 ms | 132 ms | 198 ms | 0 of 265,982 | **Met** |

In both runs no payment was recorded twice, none was lost, and the books agreed.

Its processors were busy for about 85 % of the time. So 1,000 people are close to what four processors can carry, if they also have to run the test.

**It is no proof for your server.** Repeat it there before the first customer: another machine, a slower disk or a database without the memory settings below gives other numbers.

### After "work and workers" (2027-01-02, evening)

The same machine, by now slower: the version before this work, which had reached 179 ms in the afternoon, needed 419 to 662 ms in the evening. So both versions ran in turns,
80 seconds each, on the same data. No request failed, and no payment was lost or recorded twice.

| Version | 95 of 100 within | 99 of 100 within |
|---|---|---|
| Before this work | 419, 485 and 662 ms | 497 ms, 824 ms and 974 ms |
| With this work | 413 and 628 ms | 494 and 904 ms |

Neither is faster than the other, and **both miss the target of 500 ms in some runs** with 1,000 people. Four processors have no reserve for that, above all when other
customers of the same host need them. A first comparison showed the new version slower. The list of visitor passes asked for every pass who lives in the home; now it asks once for
each home, and needs 12 ms instead of 29.

## What made it faster

Short runs of 80 seconds with 1,000 people, one after the other on the same machine:

| | Half within | 95 of 100 within | 99 of 100 within |
|---|---|---|---|
| Before | 663 ms | 1.46 s | 1.79 s |
| PostgreSQL may use more memory | 211 ms | 793 ms | 950 ms |
| That, and the changes in the program | 27 ms | 108 ms | 169 ms |

| Cause | Change |
|---|---|
| PostgreSQL starts with 128 MB of memory, whatever the server has | `shared_buffers`, `effective_cache_size`, `work_mem` and others: see [deployment](deployment.md#settings-of-postgresql) |
| The rule "whom may this person know by name?" was prepared for every query, also where it was not needed: 1 ms each time | It is a function now, and only runs when it is needed (`000034`) |
| The rules were read again for each part of a list | Queries read the people of a list once |
| Each transaction asked the database three times before its first question | Its settings go out together with its beginning |
| Each request asked who is denied something, though almost nobody is | Only for those who are |

## How it got there the first time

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
