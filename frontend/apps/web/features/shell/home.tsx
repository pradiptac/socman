"use client";

import {
  Armchair,
  BadgeCheck,
  Bell,
  CalendarDays,
  CalendarPlus,
  ClipboardCheck,
  Clock,
  FileText,
  ListChecks,
  MessageSquareWarning,
  Package,
  ReceiptText,
  Siren,
  UserRoundPlus,
  Wrench,
  type LucideIcon,
  Volleyball,
  Vote,
  Store,
  MessagesSquare,
} from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Fragment, useEffect, useState, type ReactNode } from "react";

import { Done } from "@/components/forms";
import { Round, type Tone } from "@/components/round";
import { Button, Empty, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { useClubs } from "@/features/clubs/data";
import { clubDesk } from "@/features/clubs/frame";
import { useApprovals } from "@/features/governance/approvals";
import { useMeetings } from "@/features/governance/meetings";
import { NoticeList, useNotices } from "@/features/governance/notices";
import { useDues } from "@/features/finance/data";
import { useParcels } from "@/features/gate/parcels";
import { useRequests } from "@/features/household/requests";
import { requestKinds } from "@/features/household/words";
import { useTickets } from "@/features/maintenance/tickets";
import { useWork } from "@/features/maintenance/work";
import { useUnread } from "@/features/messages/messages";
import { useGateEvents } from "@/features/gate/gate-log";
import { atTime, people, visitPurposes } from "@/features/gate/words";
import { usePolls } from "@/features/polls/data";
import { floorName, uses } from "@/features/property/words";
import { useAdverts, useReportedPosts } from "@/features/market/data";
import { useMaterial } from "@/features/safety/material";
import { useSetup } from "@/features/setup/setup";
import { Answer } from "@/features/visitors/answer";
import { useVisits } from "@/features/visitors/visitors";
import { api, call } from "@/lib/api/client";
import { formatDateTime, formatDay, formatMoney, today, untilThen } from "@/lib/format";
import { t, tx } from "@/lib/language";
import {
  decides,
  maintains,
  navigation,
  onlyGuard,
  onlyResident,
  onlyWorker,
} from "@/lib/navigation";
import { gateGoesOn, useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";
import { useQuery } from "@tanstack/react-query";

import { arrange } from "./arrange";
import { ArrangeDialog } from "./arrange-dialog";
import {
  BudgetCard,
  Card,
  Lately,
  Overview,
  RepairsCard,
  seesFigures,
  WorkloadCard,
} from "./overview";

/** In a society: what is new and what waits. Elsewhere: the first screen of the person's role. */
export function Home() {
  const router = useRouter();
  const { me, can } = useCurrent();
  const links = navigation(me).filter((item) => item.href !== "/");
  const hasHome = me.context.kind === "society" && !onlyGuard(me) && !onlyWorker(me);
  const first = hasHome ? undefined : links[0]?.href;

  useEffect(() => {
    if (first) router.replace(first);
  }, [first, router]);

  if (first) return null;
  const place = me.context.society_name || me.context.tenant_name;
  return (
    <>
      <PageHeader
        title={t("Hello, {display_name}", { display_name: me.user.display_name })}
        intro={
          links.length || me.mfa.needed
            ? t("You are signed in to {place}.", { place })
            : t(
                "You are signed in to {place}. This version has no screens for your role; you can manage your password and devices under “Your sign-in”.",
                { place },
              )
        }
        action={
          <p className="flex items-center gap-2 text-sm text-muted-foreground">
            <CalendarDays aria-hidden className="size-4.5" />
            {formatDay(today())}
          </p>
        }
      />
      <div className="space-y-8">
        {can("security.child_alert.manage") && gateGoesOn(me) && <InDanger />}
        {can("visitor.pass.create") && <AtTheGate />}
        <Arranged />
      </div>
    </>
  );
}

type Part = {
  name: string;
  /** What the person reads when they arrange the page. */
  title: string;
  may: boolean;
  /** Cards stand beside each other on a wide screen. */
  card?: boolean;
  /** Something waits for the person there, so it can move but not go. */
  stays?: boolean;
  show: () => ReactNode;
};

/** What the page can show, in the order that it has until somebody changes it. */
function useParts(): Part[] {
  const { me, can } = useCurrent();
  const office = !onlyResident(me);
  return [
    {
      name: "figures",
      title: t("How the society stands"),
      may: seesFigures(me),
      show: () => <Overview />,
    },
    { name: "for_you", title: t("For you"), may: true, stays: true, show: () => <ForYou /> },
    {
      name: "actions",
      title: t("What you need most"),
      may: !office,
      show: () => <QuickActions />,
    },
    {
      name: "budget",
      title: t("Spent of the budget"),
      may: office && can("finance.report.view") && can("finance.invoice.view"),
      card: true,
      show: () => <BudgetCard />,
    },
    {
      name: "repairs",
      title: t("Where repairs stand"),
      may: office && maintains(can),
      card: true,
      show: () => <RepairsCard />,
    },
    {
      name: "workload",
      title: t("Who has repairs to do"),
      may: office && can("maintenance.ticket.assign"),
      card: true,
      show: () => <WorkloadCard />,
    },
    {
      name: "units",
      title: t("Your units"),
      may: !office && can("property.unit.view"),
      card: true,
      show: () => <MyUnits />,
    },
    {
      name: "notices",
      title: t("Notices"),
      may: can("society.notice.view"),
      card: true,
      show: () => <LatestNotices />,
    },
    {
      name: "meetings",
      title: t("Next meetings"),
      may: can("society.committee.view"),
      card: true,
      show: () => <NextMeetings />,
    },
    {
      name: "latest",
      title: t("What happened last"),
      may: office,
      card: true,
      show: () => <Lately />,
    },
    {
      name: "clubs",
      title: t("Where you work"),
      may: can("club.club.view"),
      card: true,
      show: () => <WhereYouWork />,
    },
    {
      name: "requests",
      title: t("Waiting for the office"),
      may: can("property.move_request.create"),
      card: true,
      show: () => <OpenRequests />,
    },
  ].filter((part) => part.may);
}

/** The parts of the page in the order of the person, and the way to change it. */
function Arranged() {
  const { societyId } = useCurrent();
  const parts = useParts();
  const { open, done, show, close, finish } = useDialogs<{ name: "arrange" }>();
  const { data, isError } = useQuery({
    queryKey: ["start-page", societyId],
    queryFn: async () => (await call(api.GET("/me/home"))).data,
  });
  // The usual order shows when the own one cannot be read. Before that, things would jump.
  if (!data && !isError) return null;
  const rows = arrange(parts, data);
  const groups: Part[][] = [];
  for (const { part, shown } of rows) {
    if (!shown) continue;
    const last = groups.at(-1);
    if (part.card && last?.[0]!.card) last.push(part);
    else groups.push([part]);
  }
  return (
    <>
      {groups.map((group) =>
        group[0]!.card ? (
          // Two columns that fill up by themselves, since nobody has all of these cards.
          <div
            key={group[0]!.name}
            className="gap-6 empty:hidden lg:columns-2 [&>*]:mb-6 [&>*]:break-inside-avoid"
          >
            {group.map((part) => (
              <Fragment key={part.name}>{part.show()}</Fragment>
            ))}
          </div>
        ) : (
          <Fragment key={group[0]!.name}>{group[0]!.show()}</Fragment>
        ),
      )}
      <div>
        <Done message={done} />
        {data && (
          <Button variant="quiet" onClick={() => show({ name: "arrange" })}>
            {t("Arrange this page")}
          </Button>
        )}
      </div>
      {open && (
        <ArrangeDialog
          rows={rows.map(({ part, shown }) => ({ ...part, shown, usual: parts.indexOf(part) }))}
          onClose={close}
          onDone={finish}
        />
      )}
    </>
  );
}

/** What waits for the person. The parts say by themselves whether there is something. */
function ForYou() {
  const { me, can } = useCurrent();
  return (
    // Without any, the heading goes too.
    <section aria-labelledby="for-you" className="not-has-[li]:hidden">
      <h2 id="for-you" className="mb-3">
        {t("For you")}
      </h2>
      <Panel>
        <ul className="divide-y divide-border">
          {can("security.material.approve") && <ThingsToDecide />}
          {decides(can) && <Waiting />}
          {can("community.advert.moderate") && <AdvertsToCheck />}
          {can("community.advert.moderate") && <PostsToCheck />}
          {can("security.override.review") && <InsideTooLong />}
          {can("security.override.review") && <ToReview />}
          {can("maintenance.ticket.create") && onlyResident(me) && <ToConfirm />}
          {maintains(can) && <MaintenanceWork />}
          {me.roles.includes("resident") && can("finance.invoice.view") && <ToPay />}
          {can("club.club.view") && <ClubDues />}
          {can("visitor.pass.create") && <MyParcels />}
          {can("society.poll.answer") && <PollsToAnswer />}
          {can("society.settings.manage") && <StepsLeft />}
          {can("society.problem.manage") && <ProblemsToAnswer />}
          <NewMessages />
        </ul>
      </Panel>
    </section>
  );
}

/** Always in the same place, so that nobody has to look for it. */
function InDanger() {
  return (
    <Link
      href="/safety"
      className="flex min-h-14 items-center justify-center gap-3 rounded-xl bg-destructive px-4 font-semibold text-white shadow-xs sm:px-6 sm:text-lg hover:brightness-110 sm:inline-flex"
    >
      <Siren aria-hidden className="size-6 shrink-0" />
      {t("Emergency: call or raise an alarm")}
    </Link>
  );
}

/** One thing that waits, or is new. */
function Item({
  Icon,
  attention = false,
  children,
}: {
  Icon: LucideIcon;
  attention?: boolean;
  children: ReactNode;
}) {
  return (
    <li className="flex items-center gap-3 px-4 py-3">
      <Round Icon={Icon} tone={attention ? "sun" : "mint"} />
      <p className="min-w-0 flex-1">{children}</p>
    </li>
  );
}

/** What residents come for most. */
function QuickActions() {
  const { me, can } = useCurrent();
  const clubs = useClubs();
  if (!onlyResident(me)) return null;
  const actions: [string, string, LucideIcon, boolean, Tone][] = [
    ["/visitors?invite=1", t("Invite somebody"), UserRoundPlus, can("visitor.pass.create"), "mint"],
    ["/maintenance?new=1", t("Ask for a repair"), Wrench, can("maintenance.ticket.create"), "sun"],
    ["/clubs", t("Book in a club"), CalendarPlus, !!clubs.data?.length, "sky"],
    ["/documents", t("Read the rules"), FileText, can("documents.document.view"), "iris"],
  ];
  const shown = actions.filter(([, , , may]) => may);
  if (shown.length === 0) return null;
  return (
    <ul className="grid grid-cols-2 gap-3 lg:grid-cols-4">
      {shown.map(([href, words, Icon, , tone]) => (
        <li key={href}>
          <Link
            href={href}
            onPointerMove={(event) => {
              const box = event.currentTarget.getBoundingClientRect();
              event.currentTarget.style.setProperty("--x", `${event.clientX - box.left}px`);
              event.currentTarget.style.setProperty("--y", `${event.clientY - box.top}px`);
            }}
            className="spotlight flex h-full min-h-24 flex-col justify-between gap-3 rounded-xl border border-border/70 bg-card p-4 font-medium shadow-sm hover:border-primary"
          >
            <Round Icon={Icon} tone={tone} />
            {words}
          </Link>
        </li>
      ))}
    </ul>
  );
}

/** Things that somebody wants to take out now. Each of them opens on its own screen. */
function ThingsToDecide() {
  const passes = useMaterial();
  const waiting = passes.data?.filter((pass) => pass.status === "waiting") ?? [];
  return waiting.map((pass) => (
    <Item key={pass.id} Icon={Armchair} attention>
      {tx(
        "Somebody wants to take this out of the gate: <1>{items}</1>{unit_code}",
        { items: pass.items, unit_code: pass.unit_code && `, ${pass.unit_code}` },
        {
          1: (inner) => (
            <Link href={`/material/${pass.id}`} className="link">
              {inner}
            </Link>
          ),
        },
      )}
    </Item>
  ));
}

/** "20+" where only the first page was counted. */
const atLeast = (count: number, { hasNextPage }: { hasNextPage: boolean }) =>
  hasNextPage ? `${count}+` : count;

function InsideTooLong() {
  const visits = useVisits({ too_long: true });
  const count = visits.data?.length ?? 0;
  if (count === 0) return null;
  return (
    <Item Icon={Clock} attention>
      <Link href="/visitors?too_long=1" className="link">
        {t("{value} inside for a long time", {
          value:
            count === 1
              ? t("1 visitor is")
              : t("{count} visitors are", { count: atLeast(count, visits) }),
        })}
      </Link>
    </Item>
  );
}

/** For a society that has just begun. */
function StepsLeft() {
  const open = useSetup().data?.filter((step) => step.status === "open").length ?? 0;
  if (open === 0) return null;
  return (
    <Item Icon={ListChecks}>
      <Link href="/setup" className="link">
        {open === 1
          ? t("1 of the first steps is open")
          : t("{count} of the first steps are open", { count: open })}
      </Link>
    </Item>
  );
}

function ProblemsToAnswer() {
  const { societyId } = useCurrent();
  const open = usePages(["problems", societyId, true], (cursor) =>
    call(
      api.GET("/societies/{societyId}/problems", {
        params: { path: { societyId }, query: { cursor, open: true } },
      }),
    ),
  );
  const count = open.data?.length ?? 0;
  if (count === 0) return null;
  return (
    <Item Icon={MessageSquareWarning} attention>
      <Link href="/problems" className="link">
        {count === 1
          ? t("1 report about the application waits for an answer")
          : t("{count} reports about the application wait for an answer", {
              count: atLeast(count, open),
            })}
      </Link>
    </Item>
  );
}

/** Someone waits for an answer, so this comes before everything else. */
function AtTheGate() {
  const { me, societyId } = useCurrent();
  const [done, setDone] = useState<string>();
  const visits = useQuery({
    queryKey: ["waiting-visits", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/visits", {
            params: { path: { societyId }, query: { waiting: true } },
          }),
        )
      ).data,
    // They have five minutes to answer.
    staleTime: 0,
    refetchInterval: 10_000,
  });
  const waiting = visits.data ?? [];
  if (waiting.length === 0) return <Done message={done} />;
  return (
    <Section title={t("Waiting at the gate")}>
      <Panel className="border-2 border-warning">
        <ul className="divide-y divide-border">
          {waiting.map((visit) => (
            <li key={visit.id} className="space-y-3 px-4 py-4">
              <p>
                <Link href={`/visits/${visit.id}`} className="link text-xl">
                  {visit.visitor_name}
                </Link>
                <span className="block text-muted-foreground">
                  {[
                    visitPurposes[visit.purpose],
                    people(visit.party_size),
                    t("for {unit_code}", { unit_code: visit.unit_code }),
                    t("since {value}", { value: atTime(visit.created_at) }),
                  ].join(", ")}
                </span>
                {visit.kind === "scan" && (
                  <span className="block text-sm text-muted-foreground">
                    {t("They asked with the code at the gate. What they entered is not checked.")}
                  </span>
                )}
              </p>
              {/* Whoever has another role as well may see visitors of others. They answer on the next screen. */}
              {gateGoesOn(me) && onlyResident(me) && (
                <Answer visitId={visit.id} name={visit.visitor_name} onDone={setDone} />
              )}
            </li>
          ))}
        </ul>
      </Panel>
    </Section>
  );
}

function MyParcels() {
  const parcels = useParcels();
  const count = parcels.data?.filter((parcel) => parcel.status === "at_gate").length ?? 0;
  if (count === 0) return null;
  return (
    <Item Icon={Package}>
      <Link href="/parcels" className="link">
        {t("{value} for you at the gate", {
          value: count === 1 ? t("1 parcel waits") : t("{count} parcels wait", { count }),
        })}
      </Link>
    </Item>
  );
}

function PostsToCheck() {
  const reported = useReportedPosts("open");
  const waiting = reported.data?.length;
  if (!waiting) return null;
  return (
    <Item Icon={MessagesSquare} attention>
      <Link href="/reported-posts" className="link">
        {waiting === 1
          ? t("1 message was reported")
          : t("{waiting} messages were reported", { waiting })}
      </Link>
    </Item>
  );
}

function AdvertsToCheck() {
  const reported = useAdverts({ list: "reported" });
  const waiting = reported.data?.length;
  if (!waiting) return null;
  return (
    <Item Icon={Store} attention>
      <Link href="/reported-adverts" className="link">
        {waiting === 1
          ? t("1 advert was reported")
          : t("{waiting} adverts were reported", { waiting })}
      </Link>
    </Item>
  );
}

function PollsToAnswer() {
  const polls = usePolls();
  return polls.data?.items
    .filter((poll) => poll.waits_for_reader)
    .map((poll) => (
      <Item key={poll.id} Icon={Vote}>
        {tx(
          "Say what you think: <1>{title}</1>, until {day}",
          { title: poll.title, day: formatDay(poll.last_day) },
          {
            1: (inner) => (
              <Link href={`/polls/${poll.id}`} className="link">
                {inner}
              </Link>
            ),
          },
        )}
      </Item>
    ));
}

function ToPay() {
  const dues = useDues({ mine: true });
  if (!dues.data?.due_minor) return null;
  const { due_minor, overdue_minor, currency } = dues.data;
  return (
    <Item Icon={ReceiptText} attention={overdue_minor > 0}>
      {tx(
        "<1>{due_minor} to pay</1> for your unit{overdue_minor}",
        {
          due_minor: formatMoney(due_minor, currency),
          overdue_minor:
            overdue_minor > 0 &&
            t(", of which {overdue_minor} is late", {
              overdue_minor: formatMoney(overdue_minor, currency),
            }),
        },
        {
          1: (inner) => (
            <Link href="/my-bills" className="link">
              {inner}
            </Link>
          ),
        },
      )}
    </Item>
  );
}

function ClubDues() {
  const clubs = useClubs();
  return clubs.data?.map(
    ({ id, name, currency, membership: m }) =>
      !!m?.open_minor && (
        <Item key={id} Icon={ReceiptText} attention={m.blocked}>
          {tx(
            "<1>{open_minor} to pay</1> to {name}{blocked}",
            {
              open_minor: formatMoney(m.open_minor, currency),
              name,
              blocked: m.blocked && t(", and no new bookings until then"),
            },
            {
              1: (inner) => (
                <Link href={`/club-memberships/${m.id}`} className="link">
                  {inner}
                </Link>
              ),
            },
          )}
        </Item>
      ),
  );
}

function WhereYouWork() {
  const clubs = useClubs();
  const works = clubs.data?.filter((club) =>
    club.can.some((permission) => permission.startsWith("club.")),
  );
  if (!works?.length) return null;
  return (
    <Card title={t("Where you work")}>
      <ul className="space-y-3">
        {works.map((club) => (
          <li key={club.id} className="flex items-center gap-3">
            <Round Icon={Volleyball} className="size-9" />
            <Link href={clubDesk(club)} className="link">
              {club.name}
            </Link>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function ToConfirm() {
  const tickets = useTickets("open");
  const done = tickets.data?.filter((ticket) => ticket.status === "done") ?? [];
  return done.map((ticket) => (
    <Item key={ticket.id} Icon={Wrench} attention>
      {tx(
        "Is this solved? <1>{title}</1>",
        { title: ticket.title },
        {
          1: (inner) => (
            <Link href={`/maintenance/${ticket.id}`} className="link">
              {inner}
            </Link>
          ),
        },
      )}
    </Item>
  ));
}

function MaintenanceWork() {
  const { me, can } = useCurrent();
  const work = useWork();
  const rows = work.data ?? [];
  const late = t("late");
  const some = [
    [
      rows.filter((t) => can("maintenance.ticket.assign") && t.status === "open"),
      t("for nobody yet"),
    ],
    [rows.filter((t) => t.assignee_id === me.user.id && t.status !== "done"), t("for you")],
    [rows.filter((t) => t.late && t.status !== "done"), late],
  ] as const;
  const words = some
    .filter(([tickets]) => tickets.length > 0)
    .map(([tickets, what]) => `${tickets.length} ${what}`);
  if (words.length === 0) return null;
  return (
    <Item Icon={Wrench} attention>
      <Link href="/work" className="link">
        {t("Maintenance work")}
      </Link>
      : {words.join(", ")}
    </Item>
  );
}

function ToReview() {
  const events = useGateEvents(true);
  const count = events.data?.length ?? 0;
  if (count === 0) return null;
  return (
    <Item Icon={ClipboardCheck} attention>
      <Link href="/gate-log" className="link">
        {t("{value} for a review", {
          value:
            count === 1
              ? t("1 exception at the gates waits")
              : t("{count} exceptions at the gates wait", { count: atLeast(count, events) }),
        })}
      </Link>
    </Item>
  );
}

function NewMessages() {
  const unread = useUnread();
  if (unread === 0) return null;
  return (
    <Item Icon={Bell}>
      <Link href="/messages" className="link">
        {unread === 1 ? t("1 new message") : t("{unread} new messages", { unread })}
      </Link>
    </Item>
  );
}

function Waiting() {
  const approvals = useApprovals();
  const count = approvals.data?.filter((approval) => approval.can_decide).length ?? 0;
  if (count === 0) return null;
  return (
    <Item Icon={BadgeCheck} attention>
      <Link href="/approvals" className="link">
        {t("{value} for you", {
          value:
            count === 1
              ? t("1 decision waits")
              : t("{count} decisions wait", { count: atLeast(count, approvals) }),
        })}
      </Link>
    </Item>
  );
}

function LatestNotices() {
  const notices = useNotices();
  return (
    <Card title={t("Notices")} href="/notices" all={t("All notices")}>
      <Loaded query={notices}>
        {(rows) => {
          const latest = rows.filter((notice) => notice.status === "published").slice(0, 5);
          return (
            <div className="-mx-4 -my-3">
              {latest.length === 0 ? (
                <Empty>{t("There are no notices at the moment.")}</Empty>
              ) : (
                <NoticeList rows={latest} />
              )}
            </div>
          );
        }}
      </Loaded>
    </Card>
  );
}

function NextMeetings() {
  const meetings = useMeetings();
  const [now] = useState(() => new Date().toISOString());
  // The list starts with the latest, so the next one is at the end.
  const next = meetings.data
    ?.filter((meeting) => meeting.status === "scheduled" && meeting.starts_at > now)
    .slice(-3)
    .reverse();
  if (!next?.length) return null;
  return (
    <Card title={t("Next meetings")} href="/meetings" all={t("All meetings")}>
      <ul>
        {next.map((meeting) => (
          // A line joins the dots of what follows one another.
          <li
            key={meeting.id}
            className="relative flex flex-wrap items-start justify-between gap-x-4 gap-y-2 pb-5 pl-6 before:absolute before:top-2 before:left-0 before:size-2.5 before:rounded-full before:bg-chart-1 after:absolute after:top-6 after:bottom-0 after:left-[0.28rem] after:w-0.5 after:bg-border last:pb-0 last:after:hidden"
          >
            <p className="min-w-0">
              <Link href={`/meetings/${meeting.id}`} className="link break-words">
                {meeting.title}
              </Link>
              <span className="block text-sm text-muted-foreground">
                {formatDateTime(meeting.starts_at)}
              </span>
            </p>
            <span className="rounded-full bg-muted px-2.5 py-0.5 text-sm font-medium">
              {untilThen(meeting.starts_at)}
            </span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function OpenRequests() {
  const { me } = useCurrent();
  const requests = useRequests();
  const waiting = requests.data?.filter((request) => request.status === "pending");
  // Someone who also works in the office finds the requests of others under “Approvals”.
  if (!waiting?.length || !onlyResident(me)) return null;
  return (
    <Section title={t("Waiting for the office")}>
      <Panel>
        <ul className="divide-y divide-border">
          {waiting.map((request) => (
            <li key={request.id} className="px-4 py-3">
              <Link href={`/requests/${request.id}`} className="link">
                {requestKinds[request.kind]}
              </Link>
              <p className="text-sm text-muted-foreground">
                {t("{unit_code}, planned for {planned_on}", {
                  unit_code: request.unit_code,
                  planned_on: formatDay(request.planned_on),
                })}
              </p>
            </li>
          ))}
        </ul>
      </Panel>
    </Section>
  );
}

function MyUnits() {
  const { societyId } = useCurrent();
  const units = usePages(["units", societyId, "", ""], (cursor) =>
    call(
      api.GET("/societies/{societyId}/units", {
        params: { path: { societyId }, query: { cursor } },
      }),
    ),
  );
  return (
    <Section title={t("Your units")}>
      <Loaded query={units}>
        {(rows) => (
          <ul className="grid gap-3">
            {rows.map((unit) => (
              <li key={unit.id}>
                <Panel className="px-4 py-3">
                  <Link href={`/units/${unit.id}`} className="link text-xl">
                    {unit.code}
                  </Link>
                  <p className="text-muted-foreground">
                    {[unit.building_name, floorName(unit), uses[unit.occupancy]]
                      .filter(Boolean)
                      .join(", ")}
                  </p>
                </Panel>
              </li>
            ))}
          </ul>
        )}
      </Loaded>
    </Section>
  );
}
