# ADR-0051: Taxes on bills and payments, and Tally

**Status:** prepared, and off. **A tax adviser has to confirm the rules first.**

- We know no rates, limits or due dates of GST or TDS. Somebody at the society enters a tax with its rate and names who confirmed it.
  Without that, no bill has a tax and nothing is kept back.
- **Two kinds:** added to bills, or kept back when a vendor is paid. The person who pays enters how much is kept back; we do
  not work it out, because the base depends on the case. The bill of the vendor counts as paid in full, and the part is owed to the tax office.
- Two reports list both by month, for the adviser. They are no tax return.
- **Tally:** a file with accounts and entries of the days that somebody chooses. It follows Tally's published XML format, but **we have
  not tried it in Tally**. The accountant tries it with a copy of their company first. Reading it twice in Tally enters everything twice.
