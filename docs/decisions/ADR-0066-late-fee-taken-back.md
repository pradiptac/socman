# ADR-0066: A late fee comes off when the payment had arrived in time

**Status:** accepted. Extends [ADR-0046](ADR-0046-lower-bills-and-waiting-expenses.md).

Somebody pays in time, and the office enters it a week later. Meanwhile a bill went out with a late fee.

- **The application proposes, a person approves.** Recording the payment asks for a credit note over the fee. It always waits for
  a second person, also below the limit of ADR-0046, because nobody typed it.
- **Only when the case is clear:** the payment arrived before the day of the bill with the fee, the fee would have been
  charged without it, and nothing was overdue with it. A payment of a part changes nothing. A person can still take
  something off by hand.
- **It goes by the day on which the money arrived**, which the office enters. The approver reads that day in the reason.
- **Bills that still wait for approval are stopped.** If such a payment is entered meanwhile, they cannot be approved. Somebody
  discards and prepares them again, so that a wrong fee does not go out at all.
- **A proposal counts only as long as its payment does.** After the payment was undone or partly paid back, it can only be turned down.
- **Undoing such a payment after the fee came off does not bring the fee back.** Whoever undoes it decides about that.
