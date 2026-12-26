# ADR-0038: Long stays, visits to the society, and desks at the buildings

**Status:** accepted for Phase 13 (owner approved four hours, and that guests who stay the night do not count)

- **Too long** is four hours, or what the society enters, or never. The worker looks each minute and says it once, to the household; for a visit to nobody's home, or if nobody in the household has a login, to the
  guards on duty. It marks a visit and never ends one: often the guard only forgot to record the exit. Household help does not count.
- **Stays the night** can be said in the invitation or later.
- **Visits to the society** (tanker, waste, school bus, office) have no unit and nobody to ask. The guard decides, and the list of who is not let in counts here too.
- **A desk at a building is a gate with a building.** Nobody comes in there. It checks the code again, says whether the visitor came in at a gate and whether they said they go to this building, and records that they
  came by. It never changes who is inside.
- **Codes for parcels.** A household can make six digits for one parcel, shown once and kept as a hash. From then on the guard needs them. After five wrong ones the household has to make a new one.
- **Whose vehicle is this?** A guard on duty enters the whole number and sees the unit, names, parking place and whether it is refused. Never a phone number, and no list to look through. Each look is audited.

**Limit.** These need a connection. Without one, a prepared device goes on with passes, entries and exits as before (ADR-0015).
