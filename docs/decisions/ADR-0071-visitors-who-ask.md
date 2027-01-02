# ADR-0071: A visitor asks a home with a code at the gate

**Status:** accepted. Extends [ADR-0014](ADR-0014-gate.md).

- **It saves the guard typing, and decides nothing.** The home has to agree, and the guard looks at the person and lets them in. If nobody
  answers, the guard cannot let this request in with a reason as with their own: they have to call, or register the visitor themselves.
- **The page tells a stranger nothing.** The answer is the same and takes the same time whether the home exists, has an account, was asked
  too often or blocked the visitor. The visitor learns the decision from the guard.
- **Limits:** three questions for a home in 15 minutes, and limits for each gate and address. Otherwise the code would be a way to disturb a home from far away.
- **The code can be photographed.** That is why a home is told that nobody has checked what was typed, and the guard that they have not
  looked at the person yet. A new code ends the old one at once.
- **The address holds it after the `#`,** so it is in no log. We keep only its hash.
- **No SMS and no WhatsApp:** they cost money, and a stranger could cause them. People who chose push only for urgent messages get none for this.
- **Off until an administrator makes a code.** A desk at a building has none.
