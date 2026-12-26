# ADR-0050: Statements of the bank

**Status:** accepted. Extends the comparison of [ADR-0018](ADR-0018-books.md), which stays.

- **Excel or CSV as the bank gives it.** The columns are found by their headings. Days are read as day before month. A file whose
  columns are not understood is refused as a whole. The file itself is not kept, only its lines.
- **The same line is taken once**, also when two files overlap. Two equal lines on one day in one file are two.
- **We suggest, a person decides.** A suggestion says why: same number, same amount, names the unit, same days. Nothing is matched
  or recorded by itself, not even if everything fits.
- A line becomes a match with an entry that is there, a payment of one or more units, or is set aside with a reason. It can
  be opened again until a finished comparison relies on it; a payment that was recorded stays and is undone as a correction.
- Money that went out is entered as an expense first and then matched, so that the approval of expenses is not avoided.
- There is no direct connection to a bank. It needs a contract, and India's account aggregators need a licensed partner.
