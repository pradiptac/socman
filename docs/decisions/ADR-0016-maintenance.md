# ADR-0016: Maintenance requests and the work on them

**Status:** accepted for Phase 5. The owner approved the deadlines, who assigns, how a request ends, and photos on
2026-12-25.

## One record from the question to the answer

A request and the work on it are one row in `maintenance.tickets`. A separate work order would repeat its state, its
person and its dates, and two state machines would have to agree. Work that comes from a plan is the same row with
`kind = 'planned'`, and an inspection is planned work with a checklist.

```
open ── assigned ── started ── done ── closed
  └────────┴───────────┴── cancelled     │
  └──────────────── reopened ────────────┘
```

- **One table of steps** in `internal/maintenance/steps.go` holds each step, the permissions that allow it, and the states
  from which it starts. The service enforces it, and the answer to the reader lists from the same table what they may do
  now (`actions`). The screens show those buttons and know no rules of their own.
- **Who confirms.** The resident who asked, or their household. For other work, someone who did not do it. Without an
  answer it closes after 3 days, and can be opened again for 7.
- Giving it to someone, or an answer that the resident can read, counts as the first reply.
- A resident can cancel until the work starts. Afterwards they write to the team.

## Teams

A team is a department. Someone belongs to it through a role that counts for that department, so there is no second list of
members to keep. Each kind of request names the team that gets it. A supervisor sees and assigns only the work of their
team, a technician only what was given to them. Kinds without a team go to those whose role counts for the whole society.

## Deadlines

- Working days, hours and holidays belong to the society, in its timezone. Deadlines are worked out when a request
  arrives and are kept with it. Changing the settings changes only what comes later.
- We read the approved times this way: hours and days count working time (Monday to Saturday, 9 to 18, unless changed),
  except for emergencies, which count day and night. "1 day" ends at the same hour on the next working day.
- At three quarters of the time the person who has the work is reminded; when it has passed, the team and the maintenance
  manager are told. `maintenance.sla_events` keeps each miss, so that later reports do not depend on settings of today.

## Who sees what

- A resident sees their own requests, the answers and the photos. Notes between staff, times, parts and checklists are
  never sent to them.
- A request about a home belongs to the household that lives there when it is made. Whoever moves in later does not see it.
- How to reach a resident is optional text. It disappears from the answer when the request ends.
- Someone sees the history of a piece of equipment only as far as they may see the work itself.

## Photos

Every photo is decoded and written again as a JPEG of at most 2000 pixels. Location, device and time are not copied, and a
file that only pretends to be a photo is refused. Up to 5 from the household and 5 from the team. A photo opens through a
signed link that works for one minute, and is loaded from the file storage, which the content security policy names as the
only other place for images.

## Equipment, plans, contracts and parts

- Equipment is never deleted. Out of use, it keeps its history, and its plans stop.
- A plan creates its work at 6 in the morning of the day, once: `maintenance.plan_runs` holds each day that was
  done. After a pause it goes on with the next day of its series and does not catch up.
- Stock changes only by adding a movement. The amount on hand is written in the same transaction, and cannot fall below
  zero.
- Contracts and warranties hold the company as text. Vendors, prices and orders come with procurement (Phase 8).

## Without a connection

Only what a technician is typing is kept on the device, until it is sent or they sign out. Starting and finishing work
needs a connection: two people could otherwise change the same work, and nothing here is as urgent as a gate (ADR-0015).
