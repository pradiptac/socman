# ADR-0061: People can delete their own account

**Status:** accepted for Phase 21 (owner approved)

Google and Apple ask that everyone can end their account in the app, and Google also wants a web page that says how. The law on personal data points the same way. Bills and gate records are the
society's, and may have to be kept.

- **The account goes, the records of the society stay.** Gone at once: the password, the second step, all sessions, the email address and phone number of the account, choices about messages, phones that got
  them, roles, places in groups, blocks, and agreements to be shown to others. Own adverts end, conversations stop.
- **What stays:** bills, payments, the gate log, the audit trail, what the person wrote with their name beside it, the network addresses of old sign-ins, and the resident's record that the office keeps.
  Nothing of this is deleted until a lawyer has named the periods ([personal data](../security/privacy.md)). The screen and the web page say so before anybody decides.
- **It needs the password.** Whoever finds an open phone cannot end the account of another person. Without the password, "Forgot password" comes first.
- **It works at once and has no way back.** The address is free again, so the office can invite the same person as somebody new.
- **Three things come in the way:** an open shift at the gate, being the only administrator of a customer account, and working for us. Each would leave others without help.
- **The office is told**, and whoever may name leads hears of a group that nobody looks after any more. The person gets a last email, in case it was somebody else.
- `/delete-account` can be read without an account. It leads through the sign-in to the same screen, so there is one way that works, not a form that somebody has to answer.

**Names stay visible.** The database shows a society only people who belong to it. Someone whose login was taken away therefore vanished from lists of what they had done. `iam.former_people` now
remembers where a person belonged, so a society still reads the name beside a gate pass or a notice, and nothing about people it never had.

**Not chosen:** waiting 30 days before it counts, which keeps data longer than people expect; and replacing names by "Deleted person", which would make the gate log useless as proof.
