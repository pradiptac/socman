# Plans, payments and blocked customers

The rules are in [ADR-0030](../decisions/ADR-0030-plans-and-invoices.md). All of it is done in the app, as platform staff.

## Before the first customer pays

1. Plans and prices, On the invoices: who sends them, the address, and how to pay. Prices can be entered only after that.
2. Enter a price for each plan, currency and term that you offer. Without one nobody can choose the plan.
3. Ask the accountant about GST. The invoices show none.

## A customer cannot change anything

Open the account. It says why.

| It says | Do |
|---|---|
| The trial is over and no plan was chosen | Their administrator chooses under Plan and invoices, also when suspended. You can choose for them |
| An invoice is late | Look for the transfer in the bank and enter it. Everything works again at once |
| Suspended by our staff | Activate it in the list of accounts. Paying does not change this |
| One part is missing, the rest works | It is not in their plan |

**The gate always works.** If it does not, that is a fault and not the plan.

To give a customer time who has not chosen yet, change the end of the trial. To let a customer off, cancel the invoice and choose "Let the customer off".

## A transfer was entered wrongly

Take it back, with the reason, and enter it again. Invoices that it paid are open again.

## An invoice is wrong

Cancel it and send another one with the units of today. Its number stays used. Each invoice shows how many units were counted on which day. "Usage" in the account shows the
highest number of each month.

## Emails or suspensions do not happen

The worker looks at each account once a day. If it was down it catches up by itself, without charging anything twice. See [outbox](outbox.md).

## Support has to see something

Open the account, "Ask to look inside". Until their administrator agrees you see nothing (ADR-0031). Write a reason that they understand: they read it.

## The account has no administrator any more, or somebody lost their second step

Two of us: [account recovery](account-recovery.md).
