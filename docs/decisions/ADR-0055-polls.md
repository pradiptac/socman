# ADR-0055: Polls show opinions, and a secret one stays secret

**Status:** accepted for Phase 18. The owner approved the answers behind it on 2026-12-26.
On 2027-01-02 they decided that elections no longer wait for a lawyer; they come with the phase after Phase 28. A poll stays no legal vote.

- **A poll is no legal vote.** Every poll says so on its screen. Elections and binding decisions stay off until a lawyer has read the bylaws. Resolutions of the committee (ADR-0010) do not change.
- **The committee and the secretary start polls** for the society, and whoever looks after a group for that group (ADR-0056).
- **The society chooses each time:** one answer for each home or for each person; the owners for matters of the society, or the people living there for daily ones. An owner of three homes answers three times.
  Shares of ownership do not count.
- **Who may answer is decided at the moment of answering.** Someone who moves in during a poll can take part, and someone who left cannot. A home that answered has answered, also after a change of tenants.
- **Everything is final once it is open:** questions, who answers, secret or not. The end can only move later. The database refuses anything else.
- **An answer can be changed until the end.** In a home, anyone who may answer can do that, and the one before hears of it, without the content.
- **The result comes after the end**, to everyone who could answer. Before it, everyone sees only how many answered, also the office.
- **What people write is for those who look after the poll**, because it can name others. It is in the order of the alphabet, without names.

## How a secret poll stays secret

- One table says who answered. Another holds the answers, with no name and no time. While the poll is open, a keyed hash joins them, so that an answer can be changed. The key is not in the database.
- At the end the answers are copied in a random order, without the hash, and the old ones are deleted. Taking away the hash alone would not do: the rows would still lie in the order in which people
  answered, and carry the number of the transaction that also wrote down who it was.
- The audit trail and messages say that someone answered, and never what.
- A result with fewer than five answers is shown to nobody, neither of the poll nor of one question in it, and a secret poll that fewer than five can answer does not open.

Known limits: if all choose the same, the result tells it. **While a secret poll is open, whoever can read the database directly could find out who chose
what**, without the key, because one transaction writes both. That is only our operations staff, and nobody through the app. Backups and the log of the database from that time keep it as long as they are kept, and
deleted rows stay in its files until it cleans up. People can give themselves away in what they write. If `ENCRYPTION_KEY` changes during a secret poll, answers given before can no
longer be changed.
