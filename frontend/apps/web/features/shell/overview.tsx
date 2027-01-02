"use client";

import { useQuery } from "@tanstack/react-query";
import {
  BadgeCheck,
  Bell,
  BriefcaseBusiness,
  CalendarDays,
  ClipboardList,
  DoorOpen,
  Megaphone,
  ReceiptText,
  ShoppingCart,
  Store,
  Volleyball,
  Wrench,
  ChartNoAxesColumn,
  type LucideIcon,
} from "lucide-react";
import Link from "next/link";
import { useId, type ReactNode } from "react";

import { Round, type Tone } from "@/components/round";
import { Empty } from "@/components/ui";
import { useDues } from "@/features/finance/data";
import { useApprovals } from "@/features/governance/approvals";
import { useWork } from "@/features/maintenance/work";
import { api, call, type Me, type TicketListItem } from "@/lib/api/client";
import { formatDateTime, formatMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { decides, maintains, onlyResident, seesDues } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";

/**
 * How the society stands, for those who work for it. Every figure comes from the screen that it leads to,
 * and nobody sees one here that they may not open there.
 */
export function Overview() {
  const { me, can } = useCurrent();
  if (onlyResident(me)) return null;
  return (
    <ul className="grid gap-4 empty:hidden sm:grid-cols-2 xl:auto-cols-fr xl:grid-flow-col xl:grid-cols-none">
      {seesDues(can) && can("finance.invoice.view") && <DuesTile />}
      {maintains(can) && <RepairsTile />}
      {can("hr.summary.view") && <StaffTile />}
      {decides(can) && <DecisionsTile />}
    </ul>
  );
}

/** Whether the person may open at least one of the screens behind the figures. */
export const seesFigures = (me: Me) => {
  const can = (permission: string) => me.permissions.includes(permission);
  return (
    !onlyResident(me) &&
    ((seesDues(can) && can("finance.invoice.view")) ||
      maintains(can) ||
      can("hr.summary.view") ||
      decides(can))
  );
};

function Tile({
  Icon,
  tone,
  href,
  label,
  value,
  detail,
}: {
  Icon: LucideIcon;
  tone: Tone;
  href: string;
  label: string;
  value: ReactNode;
  detail: string;
}) {
  return (
    <li className="min-w-0">
      <Link
        href={href}
        className="flex h-full items-center gap-4 rounded-xl border border-border/70 bg-card p-4 shadow-sm hover:border-primary"
      >
        <Round Icon={Icon} tone={tone} className="size-12" />
        <span className="min-w-0">
          <span className="block text-sm text-muted-foreground">{label}</span>
          <span className="block text-2xl leading-tight font-bold">{value}</span>
          <span className="block text-sm text-muted-foreground">{detail}</span>
        </span>
      </Link>
    </li>
  );
}

/** Whole rupees, since the paise only take room here. */
const roughly = (minor: number, currency: string) =>
  formatMoney(minor, currency).replace(/\.\d+$/, "");

function DuesTile() {
  const { data } = useDues();
  if (!data?.book_id) return null;
  return (
    <Tile
      Icon={ReceiptText}
      tone="sky"
      href="/dues"
      label={t("Homes still owe")}
      value={roughly(data.due_minor, data.currency)}
      detail={
        data.overdue_minor > 0
          ? t("{amount} of it is late", { amount: roughly(data.overdue_minor, data.currency) })
          : t("Nothing is late")
      }
    />
  );
}

/** The API sends no more than this. */
const many = (rows: TicketListItem[]) => (rows.length === 200 ? "200+" : rows.length);

function RepairsTile() {
  const { data } = useWork();
  if (!data) return null;
  const late = data.filter((ticket) => ticket.late && ticket.status !== "done").length;
  return (
    <Tile
      Icon={Wrench}
      tone="sun"
      href="/work"
      label={t("Repairs to finish")}
      value={many(data)}
      detail={late > 0 ? t("{late} late", { late }) : t("Nothing is late")}
    />
  );
}

function StaffTile() {
  const { societyId } = useCurrent();
  const { data } = useQuery({
    queryKey: ["staff-summary", societyId, "home"],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/staff-summary", { params: { path: { societyId } } }),
        )
      ).data,
  });
  if (!data?.people) return null;
  return (
    <Tile
      Icon={BriefcaseBusiness}
      tone="mint"
      href="/staff/people"
      label={t("Staff at work now")}
      value={data.present}
      detail={t("of {people}, {on_leave} on leave", {
        people: data.people,
        on_leave: data.on_leave,
      })}
    />
  );
}

function DecisionsTile() {
  const approvals = useApprovals();
  if (!approvals.data) return null;
  const mine = approvals.data.filter((approval) => approval.can_decide).length;
  const more = approvals.hasNextPage ? "+" : "";
  return (
    <Tile
      Icon={BadgeCheck}
      tone="iris"
      href="/approvals"
      label={t("Decisions that wait")}
      value={`${approvals.data.length}${more}`}
      detail={mine > 0 ? t("{mine} for you", { mine }) : t("None for you")}
    />
  );
}

/** A card with a heading and the way to the whole. */
export function Card({
  title,
  href,
  all,
  children,
}: {
  title: string;
  href?: string;
  all?: string;
  children: ReactNode;
}) {
  const id = useId();
  return (
    <section
      aria-labelledby={id}
      className="min-w-0 rounded-xl border border-border/70 bg-card p-5 shadow-sm"
    >
      <div className="mb-4 flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h2 id={id} className="text-base sm:text-lg">
          {title}
        </h2>
        {href && (
          <Link href={href} className="text-sm font-medium text-link hover:underline">
            {all}
          </Link>
        )}
      </div>
      {children}
    </section>
  );
}

/** A thin bar. The number beside it says the same, so readers of the screen aloud do not need the bar. */
function Bar({ share, className = "fill-chart-1" }: { share: number; className?: string }) {
  return (
    <svg aria-hidden className="h-2 w-full rounded-full bg-muted">
      <rect
        width={`${Math.min(100, Math.max(0, share))}%`}
        height="100%"
        rx="4"
        className={className}
      />
    </svg>
  );
}

export function BudgetCard() {
  const bookId = useDues().data?.book_id;
  const { data } = useQuery({
    queryKey: ["budget", bookId, "home"],
    enabled: !!bookId,
    queryFn: async () =>
      (
        await call(
          api.GET("/books/{bookId}/budget", { params: { path: { bookId: bookId! }, query: {} } }),
        )
      ).data,
  });
  const lines = (data?.lines ?? [])
    .flatMap((line) =>
      line.budget_minor
        ? [{ ...line, share: Math.round((line.spent_minor / line.budget_minor) * 100) }]
        : [],
    )
    .sort((a, b) => b.share - a.share)
    .slice(0, 5);
  if (!lines.length) return null;
  return (
    <Card title={t("Spent of the budget")} href="/budget" all={t("Whole budget")}>
      <ul className="space-y-4">
        {lines.map((line) => (
          <li key={line.account_id}>
            <p className="mb-1.5 flex justify-between gap-3">
              <span className="min-w-0 break-words">{line.name}</span>
              <span className="font-semibold tabular-nums">{line.share}%</span>
            </p>
            <Bar
              share={line.share}
              className={line.share > 100 ? "fill-destructive" : "fill-chart-1"}
            />
          </li>
        ))}
      </ul>
    </Card>
  );
}

const stages: { status: TicketListItem["status"]; name: string; stroke: string; dot: string }[] = [
  {
    status: "done",
    get name() {
      return t("Waiting to be confirmed");
    },
    stroke: "stroke-chart-1",
    dot: "bg-chart-1",
  },
  {
    status: "started",
    get name() {
      return t("In progress");
    },
    stroke: "stroke-chart-2",
    dot: "bg-chart-2",
  },
  {
    status: "open",
    get name() {
      return t("Nobody has it yet");
    },
    stroke: "stroke-chart-3",
    dot: "bg-chart-3",
  },
  {
    status: "assigned",
    get name() {
      return t("To start");
    },
    stroke: "stroke-chart-4",
    dot: "bg-chart-4",
  },
];

export function RepairsCard() {
  const { data } = useWork();
  if (!data?.length) return null;
  const parts = stages.map((stage) => ({
    ...stage,
    count: data.filter((ticket) => ticket.status === stage.status).length,
  }));
  const shown = parts.filter((part) => part.count > 0);
  // Of 100 around the ring, with a gap between two parts that touch.
  const gap = shown.length > 1 ? 1.2 : 0;
  const starts = shown.map(
    (_, i) => (shown.slice(0, i).reduce((sum, part) => sum + part.count, 0) / data.length) * 100,
  );
  return (
    <Card title={t("Where repairs stand")} href="/work" all={t("All work")}>
      <div className="flex flex-wrap items-center justify-center gap-6">
        <div className="relative size-36 shrink-0">
          <svg aria-hidden viewBox="0 0 120 120" className="size-full -rotate-90">
            {shown.map((part, i) => (
              <circle
                key={part.status}
                cx="60"
                cy="60"
                r="50"
                fill="none"
                strokeWidth="16"
                pathLength="100"
                strokeDasharray={`${Math.max(0.5, (part.count / data.length) * 100 - gap)} 100`}
                strokeDashoffset={-starts[i]!}
                className={part.stroke}
              >
                <title>{`${part.name}: ${part.count}`}</title>
              </circle>
            ))}
          </svg>
          <p className="pointer-events-none absolute inset-0 grid place-content-center text-center">
            <span className="text-2xl leading-tight font-bold">{many(data)}</span>
            <span className="text-sm text-muted-foreground">{t("to finish")}</span>
          </p>
        </div>
        <ul className="min-w-44 flex-1 space-y-2">
          {parts.map((part) => (
            <li key={part.status} className="flex items-center gap-2.5">
              <span aria-hidden className={`size-2.5 shrink-0 rounded-full ${part.dot}`} />
              <span className="min-w-0 flex-1">{part.name}</span>
              <span className="font-semibold tabular-nums">{part.count}</span>
            </li>
          ))}
        </ul>
      </div>
    </Card>
  );
}

export const initials = (name: string) => {
  const letters = name.split(/\s+/).map((word) => word[0]);
  return [letters[0], letters.length > 1 && letters.at(-1)].filter(Boolean).join("").toUpperCase();
};

export function WorkloadCard() {
  const { data } = useWork();
  const people = new Map<string, { name: string; count: number }>();
  for (const { assignee_id, assignee_name, status } of data ?? []) {
    if (!assignee_id || !assignee_name || status === "done") continue;
    const before = people.get(assignee_id)?.count ?? 0;
    people.set(assignee_id, { name: assignee_name, count: before + 1 });
  }
  const rows = [...people].sort(([, a], [, b]) => b.count - a.count).slice(0, 5);
  if (!rows.length) return null;
  const most = rows[0]![1].count;
  return (
    <Card title={t("Who has repairs to do")} href="/work" all={t("All work")}>
      <ul className="space-y-4">
        {rows.map(([id, { name, count }]) => (
          <li key={id} className="flex items-center gap-3">
            <span
              aria-hidden
              className="grid size-9 shrink-0 place-items-center rounded-full bg-sky-soft text-sm font-semibold text-sky"
            >
              {initials(name)}
            </span>
            <span className="min-w-0 flex-1">
              <span className="mb-1.5 flex justify-between gap-3">
                <span className="truncate">{name}</span>
                <span className="font-semibold tabular-nums">{count}</span>
              </span>
              <Bar share={(count / most) * 100} className="fill-chart-2" />
            </span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

const topics: Record<string, [LucideIcon, Tone]> = {
  notices: [Megaphone, "mint"],
  meetings: [CalendarDays, "iris"],
  approvals: [BadgeCheck, "iris"],
  requests: [ClipboardList, "sky"],
  gate: [DoorOpen, "sky"],
  maintenance: [Wrench, "sun"],
  bills: [ReceiptText, "sky"],
  clubs: [Volleyball, "mint"],
  purchasing: [ShoppingCart, "sun"],
  staff: [BriefcaseBusiness, "mint"],
  reports: [ChartNoAxesColumn, "iris"],
  neighbours: [Store, "sun"],
};

/** The latest messages to the reader. Opening one here leaves it new, as the list of messages says so. */
export function Lately() {
  const { me, societyId } = useCurrent();
  const office = !onlyResident(me);
  const { data } = useQuery({
    queryKey: ["messages", societyId, "latest"],
    enabled: office,
    queryFn: async () =>
      (await call(api.GET("/notifications", { params: { query: { limit: 5 } } }))).data,
  });
  if (!office || !data) return null;
  return (
    <Card title={t("What happened last")} href="/messages" all={t("Everything")}>
      {data.length === 0 ? (
        <Empty>{t("Nothing yet.")}</Empty>
      ) : (
        <ul className="space-y-4">
          {data.map((message) => {
            const [Icon, tone] = topics[message.topic] ?? [Bell, "mint"];
            return (
              <li key={message.id} className="flex items-start gap-3">
                <Round Icon={Icon} tone={tone} className="size-9" />
                <p className="min-w-0">
                  <Link href={message.path} className="font-medium break-words hover:underline">
                    {message.title}
                  </Link>
                  <span className="block text-sm text-muted-foreground">
                    {formatDateTime(message.created_at)}
                  </span>
                </p>
              </li>
            );
          })}
        </ul>
      )}
    </Card>
  );
}
