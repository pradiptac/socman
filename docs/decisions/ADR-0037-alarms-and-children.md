# ADR-0037: Alarms, and children who leave alone

**Status:** accepted for Phase 13 (owner approved who hears an alarm, that we call nobody, and that a parent turns the message about a child on)

## Alarms

- **The app calls no police, fire brigade or ambulance, and says so on each screen where someone might think it does.** It shows the numbers to call, which the society enters.
  Until then it shows 112 for a society in India.
- **Guards on duty and the supervisor hear it**, on their screen with a sound and as an urgent message. The sound goes on until somebody says "I am going there". The person who raised the
  alarm sees who comes and when.
- **The household hears nothing from us.** Somebody who is threatened at home must be able to call for help unseen. Only the person who raised the alarm sees it.
- **Emergency contacts get an SMS only if the resident turned that on for this contact**, the society uses SMS and a company for SMS is connected. The SMS names the person and the society, and not
  what happened. The page shows what became of each one.
- **"It was a mistake" ends nothing.** Somebody may have been made to say it. A guard looks, and ends the alarm with a note.
- **A guard sees the phone numbers of the contacts only after saying that they are going there.** It is in the audit trail.
- **Pressing twice within a minute is one alarm. Anything else is a new one**, which ends the open one of the same person. Otherwise an alarm that a guard forgot to end would swallow the next.
- An alarm goes on while an account is suspended, as the gate does.

**Limits.** It needs a phone with a connection. A browser plays no sound until somebody has touched the page once. If no guard is on duty, only the supervisor and, without one, the office hear it. So the
page tells people first to call for help themselves.

## Children

- **Nothing is on by itself.** A person who lives in the unit confirms that they are a parent or guardian and enters what the child is called. No age, no picture, no phone.
- The guard asks a child who leaves without an adult for the name and unit, chooses it, and the logins of the household hear "A child of your household has left alone". The name is not in the message, which
  shows on locked screens.
- **The guard never holds the child back.** They record; the parents decide.
- Guards see names only for one unit at a time. There is no list of children for guards, the supervisor or the office. The household sees the last seven days.
- We cannot check who is a parent. Another adult of the household could turn it on, which everybody who lives there can see and turn off.

A lawyer has to say whether this needs more under the rules for data of children ([privacy](../security/privacy.md)).
