# ADR-0088: Groups at the gate

**Status:** accepted by the owner.

- **One pass can hold up to 50 names.** The guard scans one code and ticks who has come. The others can come later with the same code, and each leaves alone or together.
- **Names are data of visitors** like any other: the household, the guards on duty and the supervisor see them. No phone number and no picture of anybody in the group.
- **A pass for one visit is used up when everybody on it has come.** Who came and left does not come in again with it.
- **Two people with the same name are refused** when the list is written, because the guard could not tell them apart.
- **Nobody is inside twice.** The database refuses it, also when two gates let the same person in at the same moment.
- **Without internet** the guard ticks names too. The device remembers who came and who left through it. It cannot know who came through another gate meanwhile; the server keeps what it can and lists the rest for the supervisor, as for other visits (ADR-0015).
- **A reader does not open for a group**, neither at a barrier nor at the door of a building. Nobody would tick the names there.
- **The release before this one knows no names.** If it has to run again for a while, it lets a group in as a whole. A trigger in the database lets everybody of a visit leave with it, so nobody stays inside on paper, and a pass that was used without names counts as used.
