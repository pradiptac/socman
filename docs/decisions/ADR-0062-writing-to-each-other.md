# ADR-0062: Rules, blocking and a word list for what people write to each other

**Status:** accepted for Phase 21 (owner approved)

The stores accept an app in which people write to each other only with rules, a filter, a way to report and a way to block. It is also right by itself: neighbours cannot avoid each other.

**House rules.** Residents agree once in each society before they write an advert, a message, a group notice or a group poll. Our rules are the same everywhere and stand in the four languages; the society's own rules
for adverts are shown below them. When ours change in meaning, `manners.Rules` goes up and everyone is asked again. The office writes in the name of the society and is not asked.

**Blocking.**

- It starts from something the other one wrote. So nobody needs a list of neighbours, and the IDs of people stay inside.
- Neither sees the adverts of the other, and neither writes. A group notice by the blocked person does not reach the one who blocked. Notices from the office always arrive.
- **The other person is not told.** Their conversation looks like any that was stopped. They may still guess it.
- Group polls and the list of people in a group still show, because leaving out one person would make a result wrong.
- It holds in one society. Both can undo only their own block.

**Reports.** Adverts keep what they have (ADR-0057). A conversation or a group notice can now be shown to the office too.

- Whoever reports a conversation shows it, up to that moment. Without a report the office cannot read it. Each reading is in the audit trail.
- A person of the office does not see a report about themselves.
- One decision settles all reports about the same thing. The office gives a reason, which the person concerned reads. They are not told who reported.
- Ending somebody's login stays a separate step of the office.

**Word list.** Short, in `backend/internal/manners/words.txt`, and only for whole words, so that it does not refuse harmless ones. It sees through simple disguises ("b1tch", repeated letters). A society adds up to 200 of its own. The answer names the
word, so that the person can write it differently.

**Not chosen:** checking by a computer service, which would send private messages to another company; and hiding words with stars, which leaves the insult.

**Limits.** A list misses most insults, above all in Hindi, Kannada and Marathi, and those in pictures. Native speakers have to add to it. Reports and people do the real work.
