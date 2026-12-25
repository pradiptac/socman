# ADR-0008: Residents and dated relationships

**Status:** accepted for Phase 2 (owner approved question 1 of the blueprint review)

- **A resident is a person or organisation in a society's register**, with or without a login. Companies,
  children and absent owners often have none. A login is linked by invitation and can be taken off again.
- **Ownership, occupancy, household membership and committee terms are periods.** The end is the first day that no
  longer counts, so one owner can end and the next begin on the same day without a gap or overlap. The database
  refuses overlaps. "Today" is today in the timezone of the society.
- **History cannot be rewritten.** A trigger allows only the end of a period, the verification and the proof to
  change, and no row to be deleted. The service also refuses to move an end later or to touch a finished period. A
  mistake is *rejected* with a reason and stays readable.
- **Access follows the dates; it is never stored.** `property.current_access` lists who owns (verified) or lives in a
  unit today. The `resident` role comes from that view and cannot be given by hand. Nobody has to remember to
  remove a former occupant, and no nightly job has to succeed.
- **`resident` roles given by hand in Phase 1 keep working** until someone takes them away under Roles. Register those
  people as residents first, or they lose the society from their workspaces.
- **An unverified owner has no access.** The administrator who records an owner may also verify them, because many
  societies have only one. The audit trail marks this.
- **Residents see little of each other:** the owners of their own unit, and the household they live in. No contact
  details, no history. A unit that is not theirs does not exist for them.

Shares are whole hundredths of a percent, and may be unknown. Together they cannot exceed the whole.
