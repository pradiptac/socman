# ADR-0043: Bringing in lists

**Status:** accepted.

A society begins with units, people, vehicles and unpaid dues from an Excel workbook or a CSV file.

- **Look first, then save.** The same file is sent twice: once to check, once to save. Every mistake is listed with its row
  before anything is saved, and the file is saved whole or not at all.
- **The file is not kept.** It holds the personal data of a whole society. The audit trail records who brought in how much.
- **It only adds.** What is already there is a mistake in the file, never overwritten.
- **Owners need a tick** that they were compared with their papers. It takes the place of the proof for each one, and counts
  as the decision of the person who saves. Sales after that go the usual way, with proof and a second person.
- **Unpaid dues become a billing run** called "Dues from before", which a second person approves like any other. They have no
  accounting rule of their own. Money paid ahead is entered as a payment.
- **People are recognised** by name together with email or phone. Two of the same name without either are two people.
- **Limits:** 5 MB, 3,000 rows, 40 columns, 20,000 lines, and a limit on what a workbook may unpack to. Formulas are not
  calculated: the value that Excel stored is read.
- **Invitations go out separately**, when the register is right.
