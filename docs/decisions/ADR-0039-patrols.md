# ADR-0039: Patrols

**Status:** accepted for Phase 13 (owner approved QR codes at the points, and no tracking)

- **A guard scans a printed QR code at each point.** No position is asked for or kept.
- The code holds a random token, shown once for printing. The database holds only its hash. A new code for a point makes the printed one worthless.
- Points can be passed in any order, during a shift, one round at a time. A round ends when the guard says so or with the shift.
- A round keeps the points as they were when it ended, so a later change does not make an old round look incomplete.
- **The supervisor and the office hear of two things:** a round that left points out, with the guard's reason, and one that was due and that nobody started from half an hour before until half an hour after.

**Limits.** A scan proves that somebody had the code in front of a camera at that time. A photograph of it would do as well. Tags that cannot be copied need special phones and are a later choice. The screen says so to
the supervisor. A place without a connection cannot be recorded there; the guard says so in the note.
