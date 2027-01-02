import { t } from "@/lib/language";

/**
 * Names that CommunityOS gives by itself, in the language of the reader. A name that somebody wrote is not in these
 * lists and stays as it is. Where a name is edited, the form holds the stored one.
 */
const accounts: Record<string, () => string> = {
  "Dues from units": () => t("Dues from units"),
  "Owed by others": () => t("Owed by others"),
  "Deposits paid": () => t("Deposits paid"),
  "Fixed deposits": () => t("Fixed deposits"),
  "Parts in the store": () => t("Parts in the store"),
  "Paid ahead by units": () => t("Paid ahead by units"),
  "Bills to pay": () => t("Bills to pay"),
  "Owed to vendors": () => t("Owed to vendors"),
  "Pay owed to staff": () => t("Pay owed to staff"),
  "Deposits held": () => t("Deposits held"),
  "Deposits of units": () => t("Deposits of units"),
  "Taxes to pay": () => t("Taxes to pay"),
  "Opening balances": () => t("Opening balances"),
  "Reserve fund": () => t("Reserve fund"),
  "Maintenance charges": () => t("Maintenance charges"),
  "Late fees": () => t("Late fees"),
  "Interest from the bank": () => t("Interest from the bank"),
  "Other income": () => t("Other income"),
  "Pay of staff": () => t("Pay of staff"),
  Security: () => t("Security"),
  Cleaning: () => t("Cleaning"),
  "Repairs and maintenance": () => t("Repairs and maintenance"),
  "Used from the store": () => t("Used from the store"),
  "Electricity and water": () => t("Electricity and water"),
  "Office and administration": () => t("Office and administration"),
  "Bank charges": () => t("Bank charges"),
  "Other expenses": () => t("Other expenses"),
  "Owed by members": () => t("Owed by members"),
  "Owed to members": () => t("Owed to members"),
  Memberships: () => t("Memberships"),
  Bookings: () => t("Bookings"),
  "Events and classes": () => t("Events and classes"),
  Restaurant: () => t("Restaurant"),
  "Staff and coaches": () => t("Staff and coaches"),
  "Food and drink": () => t("Food and drink"),
  "Cash box": () => t("Cash box"),
};

const roles: Record<string, () => string> = {
  Accountant: () => t("Accountant"),
  "Club accountant": () => t("Club accountant"),
  "Club manager": () => t("Club manager"),
  "Club receptionist": () => t("Club receptionist"),
  "Club restaurant staff": () => t("Club restaurant staff"),
  "Committee member": () => t("Committee member"),
  Employee: () => t("Employee"),
  "Gate guard": () => t("Gate guard"),
  "Staff manager": () => t("Staff manager"),
  "Internal auditor": () => t("Internal auditor"),
  "Maintenance manager": () => t("Maintenance manager"),
  "Maintenance supervisor": () => t("Maintenance supervisor"),
  "Platform auditor": () => t("Platform auditor"),
  "Platform accounts": () => t("Platform accounts"),
  "Platform operations": () => t("Platform operations"),
  "Platform super administrator": () => t("Platform super administrator"),
  "Platform support": () => t("Platform support"),
  President: () => t("President"),
  "Purchasing manager": () => t("Purchasing manager"),
  Resident: () => t("Resident"),
  Secretary: () => t("Secretary"),
  "Security supervisor": () => t("Security supervisor"),
  "Society administrator": () => t("Society administrator"),
  Support: () => t("Support"),
  Technician: () => t("Technician"),
  "Account administrator": () => t("Account administrator"),
  "Account auditor": () => t("Account auditor"),
  Treasurer: () => t("Treasurer"),
  Vendor: () => t("Vendor"),
};

const duties: Record<string, () => string> = {
  "Chairs the committee and approves resolutions": () =>
    t("Chairs the committee and approves resolutions"),
  "Checks members in, books for them and takes payments": () =>
    t("Checks members in, books for them and takes payments"),
  "Does assigned maintenance work": () => t("Does assigned maintenance work"),
  "Finds vendors, compares quotations and prepares orders and contracts": () =>
    t("Finds vendors, compares quotations and prepares orders and contracts"),
  "Keeps records, meetings and notices": () => t("Keeps records, meetings and notices"),
  "Keeps society accounts": () => t("Keeps society accounts"),
  "Keeps the accounts of one club": () => t("Keeps the accounts of one club"),
  "Keeps the records of staff, their shifts, leave and pay": () =>
    t("Keeps the records of staff, their shifts, leave and pay"),
  "Onboards and maintains customer accounts": () => t("Onboards and maintains customer accounts"),
  "Our support staff, for as long as the customer lets them look": () =>
    t("Our support staff, for as long as the customer lets them look"),
  "Owns or lives in a unit now": () => t("Owns or lives in a unit now"),
  "Reads settings and audit across the account": () =>
    t("Reads settings and audit across the account"),
  "Reads society accounts and audit trail": () => t("Reads society accounts and audit trail"),
  "Reads the platform audit trail": () => t("Reads the platform audit trail"),
  "Records payments of customers and looks after their plans": () =>
    t("Records payments of customers and looks after their plans"),
  "Responsible for society accounts": () => t("Responsible for society accounts"),
  "Runs a management company or customer account": () =>
    t("Runs a management company or customer account"),
  "Runs day-to-day society administration": () => t("Runs day-to-day society administration"),
  "Runs maintenance": () => t("Runs maintenance"),
  "Runs one club": () => t("Runs one club"),
  "Runs one maintenance team": () => t("Runs one maintenance team"),
  "Runs the platform": () => t("Runs the platform"),
  "Sees customer accounts, not their data": () => t("Sees customer accounts, not their data"),
  "Sits on the managing committee": () => t("Sits on the managing committee"),
  "Supervises gates and incidents": () => t("Supervises gates and incidents"),
  "Takes table bookings, orders and payments in the restaurant": () =>
    t("Takes table bookings, orders and payments in the restaurant"),
  "Works at one gate": () => t("Works at one gate"),
  "Works for a vendor. Follows from the record of the vendor": () =>
    t("Works for a vendor. Follows from the record of the vendor"),
  "Works here now. Follows from the record of the person": () =>
    t("Works here now. Follows from the record of the person"),
};

const known = (names: Record<string, () => string>, name: string) =>
  Object.hasOwn(names, name) ? names[name]!() : name;

/** "Late fees" of the chart that a new book starts with. */
export const accountName = (name: string) => known(accounts, name);

/** "Treasurer", or several as in "Treasurer, Secretary". */
export const roleName = (names: string) =>
  names
    .split(", ")
    .map((name) => known(roles, name))
    .join(", ");

/** What a role is for. */
export const roleDuties = (description: string) => known(duties, description);
