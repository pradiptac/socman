import {
  Armchair,
  BadgeCheck,
  BadgeIndianRupee,
  Bell,
  BellRing,
  BriefcaseBusiness,
  Building2,
  CalendarClock,
  CalendarDays,
  CalendarRange,
  Car,
  ChartNoAxesColumn,
  Circle,
  CircleSlash2,
  ClipboardList,
  Contact,
  CreditCard,
  DoorOpen,
  Fence,
  FileClock,
  FileText,
  FileUp,
  Footprints,
  Gavel,
  HandHelping,
  Handshake,
  ArrowRightLeft,
  History,
  House,
  KeyRound,
  LifeBuoy,
  Languages,
  ListChecks,
  Mails,
  Megaphone,
  MessageSquareWarning,
  MessagesSquare,
  Package,
  PawPrint,
  Puzzle,
  ReceiptIndianRupee,
  ReceiptText,
  RectangleHorizontal,
  ScanEye,
  ScrollText,
  Server,
  ShieldAlert,
  ShieldCheck,
  ShoppingCart,
  SquareParking,
  Store,
  Tags,
  Ticket,
  TriangleAlert,
  Truck,
  UserRound,
  Users,
  UsersRound,
  Volleyball,
  Vote,
  Wrench,
  type LucideIcon,
} from "lucide-react";

import { t } from "@/lib/language";
import type { NavItem } from "@/lib/navigation";

/** The parts of the menu, in the order shown. The first has no heading. */
export const groups = ["", "Gate", "Money and work", "Homes and people", "Society"] as const;
type Group = (typeof groups)[number];
export const groupNames = (): Record<Group, string> => ({
  "": "",
  Gate: t("Gate"),
  "Money and work": t("Money and work"),
  "Homes and people": t("Homes and people"),
  Society: t("Society"),
});

const looks: Record<string, [LucideIcon, Group]> = {
  "/": [House, ""],
  "/messages": [Bell, ""],
  "/calendar": [CalendarRange, ""],
  "/safety": [ShieldAlert, ""],
  "/my-work": [CalendarClock, ""],
  "/vendor": [Truck, ""],
  "/approvals": [BadgeCheck, ""],
  "/my-bills": [ReceiptText, ""],

  "/gate": [DoorOpen, "Gate"],
  "/patrol": [Footprints, "Gate"],
  "/visitors": [Ticket, "Gate"],
  "/helpers": [HandHelping, "Gate"],
  "/find-help": [HandHelping, "Gate"],
  "/parcels": [Package, "Gate"],
  "/material": [Armchair, "Gate"],
  "/incidents": [TriangleAlert, "Gate"],
  "/gate-log": [History, "Gate"],
  "/blocklist": [CircleSlash2, "Gate"],
  "/patrols": [Footprints, "Gate"],
  "/gates": [Fence, "Gate"],
  "/devices": [ScanEye, "Gate"],
  "/access-cards": [CreditCard, "Gate"],
  "/club-cards": [BadgeCheck, "Gate"],

  "/finance": [BadgeIndianRupee, "Money and work"],
  "/maintenance": [Wrench, "Money and work"],
  "/purchasing/requests": [ShoppingCart, "Money and work"],
  "/staff/people": [BriefcaseBusiness, "Money and work"],
  "/staff/payroll": [BriefcaseBusiness, "Money and work"],
  "/reports": [ChartNoAxesColumn, "Money and work"],

  "/units": [Building2, "Homes and people"],
  "/rental-agreements": [FileClock, "Homes and people"],
  "/residents": [UsersRound, "Homes and people"],
  "/requests": [ClipboardList, "Homes and people"],
  "/vehicles": [Car, "Homes and people"],
  "/parking": [SquareParking, "Homes and people"],
  "/neighbours": [Contact, "Homes and people"],
  "/places": [CalendarDays, "Homes and people"],
  "/adverts": [Store, "Homes and people"],
  "/pets": [PawPrint, "Homes and people"],
  "/clubs": [Volleyball, "Homes and people"],

  "/notices": [Megaphone, "Society"],
  "/polls": [Vote, "Society"],
  "/groups": [Puzzle, "Society"],
  "/documents": [FileText, "Society"],
  "/letters": [Mails, "Society"],
  "/committees": [Handshake, "Society"],
  "/meetings": [MessagesSquare, "Society"],
  "/resolutions": [Gavel, "Society"],
  "/handovers": [ArrowRightLeft, "Society"],
  "/society": [RectangleHorizontal, "Society"],
  "/bring-in": [FileUp, "Society"],
  "/setup": [ListChecks, "Society"],
  "/problems": [MessageSquareWarning, "Society"],
  "/people": [Users, "Society"],
  "/roles": [KeyRound, "Society"],
  "/audit": [ScrollText, "Society"],

  // Management companies and our own staff have short menus, which need no parts.
  "/societies": [Building2, ""],
  "/companies": [BriefcaseBusiness, ""],
  "/managed-societies": [Handshake, ""],
  "/plan": [ReceiptIndianRupee, ""],
  "/support-access": [LifeBuoy, ""],
  "/passed-problems": [MessageSquareWarning, ""],
  "/accounts": [Users, ""],
  "/invoices": [ReceiptIndianRupee, ""],
  "/pricing": [Tags, ""],
  "/support": [LifeBuoy, ""],
  "/recovery": [KeyRound, ""],
  "/installations": [Server, ""],

  "/my-details": [UserRound, ""],
  "/emails": [BellRing, ""],
  "/security": [ShieldCheck, ""],
  "/language": [Languages, ""],
};

export function look({ href, place = href }: NavItem): { Icon: LucideIcon; group: Group } {
  const [Icon, group] = looks[place] ?? [Circle, ""];
  return { Icon, group };
}

/** What people open most, for the bar at the bottom of a phone. */
const often = [
  "/",
  "/gate",
  "/my-work",
  "/vendor",
  "/patrol",
  "/visitors",
  "/work",
  "/my-bills",
  "/messages",
  "/approvals",
];

export function shortcuts(items: NavItem[]): NavItem[] {
  const some = often.flatMap((href) => items.find((item) => item.href === href) ?? []);
  // There is room for one short word.
  const rest = items.filter((item) => !some.includes(item) && item.label.length <= 10);
  return [...some, ...rest].slice(0, 4).sort((a, b) => items.indexOf(a) - items.indexOf(b));
}
