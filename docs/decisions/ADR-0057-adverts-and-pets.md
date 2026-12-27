# ADR-0057: Adverts between neighbours, and pets

**Status:** accepted for Phase 19. The owner approved the answers behind it on 2026-12-26.

## Adverts

- **Only the same society sees them.** There is no public page and no search across societies.
- **Kinds:** for sale, to give away, wanted, services, and homes to rent or for sale. Only the verified owner of a unit can offer it.
- **30 days.** The author can renew in the last week or afterwards, and is reminded three days before the end. Each person has at most 10 open adverts, with five photos each.
- **Money is not our business.** The app takes no payment and says that the society has not checked the advert.
- **A phone number is shown only if the author enters it for that advert.** It is stored encrypted, and deleted when the advert ends or its time is over. Whoever renews it enters the number again. Without it, people write to each other in the app.
- **A conversation belongs to two people.** The office cannot read it. Either of them can stop it, and then nobody can write any more.
- **Anyone can report an advert. Each home counts once, and the third hides it** until the office removes it with a reason or shows it again. The office sees who reported; the author does not, also when they work in the office themselves. Nobody decides about their own advert. A person counts for the home where they live, or else for what they own. After the office showed an advert again, the same homes cannot hide it a second time, and it stays for a week at least.
- **The office can recommend a service from outside**, such as a plumber. It stays for a year and always has a number. The society is not a party to what they agree.
- The society can turn adverts off and write rules, which everyone reads while writing one.

## Pets

- Name, kind, photo and vaccination dates. **The home and the office see them.** Neighbours see name, kind, photo and unit only if the home chooses so, and never the vaccinations.
- The home is reminded two weeks before a vaccination is due. A date is no proof, and the app forbids nothing.
- When the household moves out, its pets are no longer shown.

## Why a module of its own

`community` knows homes and people from the views of `property`. Nothing else depends on it, so a society can turn it off without losing anything.

Known limits: whoever may read the audit trail finds there who reported an advert, also their own. If only one person in the office looks after adverts, nobody can decide about theirs. No check of pictures or words by a program; only reports find what is wrong. No adverts by companies. No ratings of services. What was reported or removed stays stored until a lawyer has confirmed a period.
