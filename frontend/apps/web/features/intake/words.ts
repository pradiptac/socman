import type { UploadReport } from "@/lib/api/client";
import { language, t } from "@/lib/language";

import words from "./words.json";

export type Kind = "units" | "people" | "vehicles" | "dues" | "bills" | "payments" | "readings";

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
    get title() {
      return t("Units");
    },
    get intro() {
      return t(
        "One row for each flat, house or shop. Buildings and floors are added by themselves.",
      );
    },
    get columns(): Table["columns"] {
      return [
        ["Building", t("The name of the building, such as Tower A."), true],
        ["Unit", t("The number on the door. Each number exists once in the society."), true],
        ["Floor", t("0 is the ground floor, -1 the first basement.")],
        ["Type", t("apartment, house, shop, office or other. Apartment if it is empty.")],
        ["Area sq ft", t("The area for the bills. Use the heading Area sq m for square metres.")],
      ];
    },
    examples: [
      ["Tower A", "A-101", "1", "apartment", "888"],
      ["Tower A", "A-102", "1", "apartment", "1250.5"],
    ],
  },
  people: {
    get title() {
      return t("Owners and residents");
    },
    get intro() {
      return t("One row for each person and unit. Whoever owns two units has two rows.");
    },
    get columns(): Table["columns"] {
      return [
        ["Unit", t("As in the list of units."), true],
        ["Name", t("The full name, or the name of the company."), true],
        ["Email", t("Needed for a login.")],
        ["Phone", t("With it the gate can call.")],
        ["Owner", t("yes or no."), true],
        ["Lives here", t("yes or no."), true],
        [
          "Relationship",
          t("main contact, spouse, child, parent, relative, flatmate, employee or other."),
        ],
        ["Share %", t("How much of the unit an owner holds. Leave it empty if it is not known.")],
        ["Since", t("The first day, such as 31/12/2020. Today if it is empty.")],
        ["Company", t("yes for a company or other organisation.")],
      ];
    },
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
    get title() {
      return t("Vehicles");
    },
    get intro() {
      return t("One row for each vehicle. Bring in the people first.");
    },
    get columns(): Table["columns"] {
      return [
        ["Unit", t("As in the list of units."), true],
        ["Registration", t("The number plate. Only a bicycle can go without."), true],
        ["Kind", t("car, motorcycle, bicycle or other. Car if it is empty.")],
        ["Person", t("Whose it is, as in the list of residents. The main contact if it is empty.")],
        ["Description", t("Such as white hatchback.")],
      ];
    },
    examples: [["A-101", "KA 01 AB 1234", "car", "", "White hatchback"]],
  },
  dues: {
    get title() {
      return t("Unpaid dues");
    },
    get intro() {
      return t(
        "What each unit owed on the day your books here begin. It becomes one set of bills, which a second person approves.",
      );
    },
    get columns(): Table["columns"] {
      return [
        ["Unit", t("As in the list of units."), true],
        ["To pay", t("The unpaid amount. Enter money paid ahead as a payment instead."), true],
      ];
    },
    examples: [
      ["A-101", "12500.00"],
      ["A-102", "0"],
    ],
  },
  bills: {
    get title() {
      return t("Bills of a month");
    },
    get intro() {
      return t(
        "For bills that were made in another program. One row for each line of a bill. They become the bills of that month, which a second person approves.",
      );
    },
    get columns(): Table["columns"] {
      return [
        ["Unit", t("As in the list of units."), true],
        ["For", t("The name of a charge, as under Monthly bills, or of an income account."), true],
        ["Amount", t("What this line comes to."), true],
      ];
    },
    examples: [
      ["A-101", "Maintenance charges", "4500.00"],
      ["A-101", "Late fees", "50.00"],
      ["A-102", "Maintenance charges", "4500.00"],
    ],
  },
  payments: {
    get title() {
      return t("Payments");
    },
    get intro() {
      return t(
        "One row for each payment that arrived. They count at once and pay the oldest bills first, like payments that you type in.",
      );
    },
    get columns(): Table["columns"] {
      return [
        ["Unit", t("As in the list of units."), true],
        ["Amount", t("What was paid."), true],
        ["Date", t("The day on which it arrived, such as 05/04/2026."), true],
        ["Method", t("transfer, upi, cheque, cash or other. Transfer if it is empty.")],
        [
          "Reference",
          t("The number of the transfer or cheque. It keeps a payment from coming in twice."),
        ],
        ["Payer", t("Who paid. The owner if it is empty.")],
      ];
    },
    examples: [
      ["A-101", "4500.00", "05/04/2026", "upi", "412345678901", ""],
      ["A-102", "4500.00", "06/04/2026", "cheque", "000123", "Ravi Shah"],
    ],
  },
  readings: {
    get title() {
      return t("Meter readings");
    },
    get intro() {
      return t("One row for each unit, with what its meter shows. All were read on the same day.");
    },
    get columns(): Table["columns"] {
      return [
        ["Unit", t("As in the list of units."), true],
        ["Reading", t("What the meter shows, with at most three decimals."), true],
        ["New meter", t("yes if the meter was changed, so that it starts again.")],
      ];
    },
    examples: [
      ["A-101", "1204.5", ""],
      ["A-102", "3.25", "yes"],
    ],
  },
};

/**
 * A heading or a fixed word such as "yes", as the empty table has it in the language of the reader. The server reads
 * both that and English: it has the same words in `backend/internal/intake/words.json`.
 */
export const inTable = (word: string): string =>
  (words as Record<string, Record<string, string>>)[language()]?.[word] ?? word;

/** A table that spreadsheet programs open with its letters intact. */
export function emptyTable(kind: Kind): string {
  const { columns, examples } = tables[kind];
  return `\uFEFF${[columns.map(([name]) => name), ...examples]
    .map((cells) => cells.map(inTable))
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
    [b.buildings, t("new building"), t("new buildings")],
    [b.units, t("unit"), t("units")],
    [b.people, t("new person"), t("new people")],
    [
      b.known,
      t("person who was in the register already"),
      t("people who were in the register already"),
    ],
    [b.owners, t("owner"), t("owners")],
    [b.households, t("household"), t("households")],
    [b.vehicles, t("vehicle"), t("vehicles")],
    [
      b.bills,
      t("bill of {total_minor}", { total_minor: money(b.total_minor) }),
      t("bills of {total_minor} together", { total_minor: money(b.total_minor) }),
    ],
    [
      b.payments,
      t("payment of {total_minor}", { total_minor: money(b.total_minor) }),
      t("payments of {total_minor} together", { total_minor: money(b.total_minor) }),
    ],
    [b.readings, t("reading"), t("readings")],
  ];
  return parts
    .filter(([count]) => count > 0)
    .map(([count, one, many]) => `${count} ${count === 1 ? one : many}`)
    .join(", ");
}
