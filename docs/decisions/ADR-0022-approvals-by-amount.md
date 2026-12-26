# ADR-0022: Approvals by amount

**Status:** accepted for Phase 8. Limits approved by the owner on 2026-12-26.

## What is approved

**The price, not the estimate.** Someone asks for something with a rough price. Purchasing accepts or declines that, asks for
prices and makes the order. The order, with its vendor and exact price, goes to those who approve. The blueprint would approve
the request, before anybody knows what it costs.

The same steps apply to contracts, and to bills that have neither an order nor a contract. A bill for an order or contract needs one approval,
because the price was approved before; if it is higher than what arrived, whoever approves writes down why.

## Who approves

| Amount | Approval |
|---|---|
| Up to ₹10,000 | The treasurer |
| Up to ₹1,00,000 | The treasurer, then the president |
| Above that | Both, and the committee has passed a resolution, which the order names |

Each society and each club can change the amounts. New amounts count for what is ordered from then on. In a club, the accountant and
the manager take the two steps.

- **Nobody approves their own purchase.** That bars who asked, who made the order, who gave the earlier approval, and everyone
  who works for the vendor. The database checks it as well (`approval_requests.barred`).
- So a club above the first limit needs three people. That is the point of the rule, and the screen says so.
- A society admin prepares purchases and does not approve them. This took away the permission they had on paper since Phase 1.

## Prices of vendors

- Above ₹25,000, three vendors have to send a price. With fewer, whoever orders writes down why, and everyone who approves reads it.
  The same goes for choosing a vendor who is not the cheapest.
- **Prices stay sealed until the time is over**, for the staff as well. A price that arrived on paper is an exception: whoever types it in
  knows it, and the comparison says that it came from paper.
- Vendors never see each other, neither names nor prices.

## Budgets

One amount for each expense account and year. A purchase that goes over it gets a warning and stays possible, because a burst pipe does not
wait for a budget. What is ordered and not billed yet counts as used.
