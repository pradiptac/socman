import type { UploadReport } from "@/lib/api/client";

export type Kind = "units" | "people" | "vehicles" | "dues" | "bills" | "payments";

type Table = {
  title: string;
  intro: string;
  /** Heading, what goes there, and whether it has to be filled in. */
  columns: [name: string, about: string, required?: true][];
  /** Rows that show how it is meant. They are part of the empty table. */
  examples: string[][];
};

export const tables: Record<Kind, Table> = {
  units: {
    title: "Units",
    intro: "One row for each flat, house or shop. Buildings and floors are added by themselves.",
    columns: [
      ["Building", "The name of the building, such as Tower A.", true],
      ["Unit", "The number on the door. Each number exists once in the society.", true],
      ["Floor", "0 is the ground floor, -1 the first basement."],
      ["Type", "apartment, house, shop, office or other. Apartment if it is empty."],
      ["Area sq ft", "The area for the bills. Use the heading Area sq m for square metres."],
    ],
    examples: [
      ["Tower A", "A-101", "1", "apartment", "888"],
      ["Tower A", "A-102", "1", "apartment", "1250.5"],
    ],
  },
  people: {
    title: "Owners and residents",
    intro: "One row for each person and unit. Whoever owns two units has two rows.",
    columns: [
      ["Unit", "As in the list of units.", true],
      ["Name", "The full name, or the name of the company.", true],
      ["Email", "Needed for a login."],
      ["Phone", "With it the gate can call."],
      ["Owner", "yes or no.", true],
      ["Lives here", "yes or no.", true],
      [
        "Relationship",
        "main contact, spouse, child, parent, relative, flatmate, employee or other.",
      ],
      ["Share %", "How much of the unit an owner holds. Leave it empty if it is not known."],
      ["Since", "The first day, such as 31/12/2020. Today if it is empty."],
      ["Company", "yes for a company or other organisation."],
    ],
    examples: [
      [
        "A-101",
        "Asha Rao",
        "asha@example.com",
        "9800000001",
        "yes",
        "yes",
        "main contact",
        "100",
        "01/04/2020",
        "",
      ],
      [
        "A-102",
        "Ravi Shah",
        "ravi@example.com",
        "9800000002",
        "yes",
        "no",
        "",
        "",
        "15/08/2018",
        "",
      ],
    ],
  },
  vehicles: {
    title: "Vehicles",
    intro: "One row for each vehicle. Bring in the people first.",
    columns: [
      ["Unit", "As in the list of units.", true],
      ["Registration", "The number plate. Only a bicycle can go without.", true],
      ["Kind", "car, motorcycle, bicycle or other. Car if it is empty."],
      ["Person", "Whose it is, as in the list of residents. The main contact if it is empty."],
      ["Description", "Such as white hatchback."],
    ],
    examples: [["A-101", "KA 01 AB 1234", "car", "", "White hatchback"]],
  },
  dues: {
    title: "Unpaid dues",
    intro:
      "What each unit owed on the day your books here begin. It becomes one set of bills, which a second person approves.",
    columns: [
      ["Unit", "As in the list of units.", true],
      ["To pay", "The unpaid amount. Enter money paid ahead as a payment instead.", true],
    ],
    examples: [
      ["A-101", "12500.00"],
      ["A-102", "0"],
    ],
  },
  bills: {
    title: "Bills of a month",
    intro:
      "For bills that were made in another program. One row for each line of a bill. They become the bills of that month, which a second person approves.",
    columns: [
      ["Unit", "As in the list of units.", true],
      ["For", "The name of a charge, as under Monthly bills, or of an income account.", true],
      ["Amount", "What this line comes to.", true],
    ],
    examples: [
      ["A-101", "Maintenance charges", "4500.00"],
      ["A-101", "Late fees", "50.00"],
      ["A-102", "Maintenance charges", "4500.00"],
    ],
  },
  payments: {
    title: "Payments",
    intro:
      "One row for each payment that arrived. They count at once and pay the oldest bills first, like payments that you type in.",
    columns: [
      ["Unit", "As in the list of units.", true],
      ["Amount", "What was paid.", true],
      ["Date", "The day on which it arrived, such as 05/04/2026.", true],
      ["Method", "transfer, upi, cheque, cash or other. Transfer if it is empty."],
      [
        "Reference",
        "The number of the transfer or cheque. It keeps a payment from coming in twice.",
      ],
      ["Payer", "Who paid. The owner if it is empty."],
    ],
    examples: [
      ["A-101", "4500.00", "05/04/2026", "upi", "412345678901", ""],
      ["A-102", "4500.00", "06/04/2026", "cheque", "000123", "Ravi Shah"],
    ],
  },
};

/** A table that spreadsheet programs open with its letters intact. */
export function emptyTable(kind: Kind): string {
  const { columns, examples } = tables[kind];
  return `\uFEFF${[columns.map(([name]) => name), ...examples]
    .map((cells) =>
      cells.map((cell) => (/[",]/.test(cell) ? `"${cell.replaceAll('"', '""')}"` : cell)).join(","),
    )
    .join("\r\n")}\r\n`;
}

/** What a file brings: "2 buildings, 40 units". `money` writes an amount. */
export function brings(
  { brings: b }: Pick<UploadReport, "brings">,
  money: (minor: number) => string,
): string {
  const parts: [number, string, string][] = [
    [b.buildings, "new building", "new buildings"],
    [b.units, "unit", "units"],
    [b.people, "new person", "new people"],
    [b.known, "person who was in the register already", "people who were in the register already"],
    [b.owners, "owner", "owners"],
    [b.households, "household", "households"],
    [b.vehicles, "vehicle", "vehicles"],
    [b.bills, `bill of ${money(b.total_minor)}`, `bills of ${money(b.total_minor)} together`],
    [
      b.payments,
      `payment of ${money(b.total_minor)}`,
      `payments of ${money(b.total_minor)} together`,
    ],
  ];
  return parts
    .filter(([count]) => count > 0)
    .map(([count, one, many]) => `${count} ${count === 1 ? one : many}`)
    .join(", ");
}
