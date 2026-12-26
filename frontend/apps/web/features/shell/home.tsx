"use client";

import {
  Armchair,
  BadgeCheck,
  Bell,
  CalendarPlus,
  ClipboardCheck,
  Clock,
  FileText,
  Package,
  ReceiptText,
  Siren,
  UserRoundPlus,
  Wrench,
  type LucideIcon,
} from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";

import { Done } from "@/components/forms";
import { Empty, Loaded, PageHeader, Panel, Section } from "@/components/ui";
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
import { floorName, uses } from "@/features/property/words";
import { useMaterial } from "@/features/safety/material";
import { Answer } from "@/features/visitors/answer";
import { useVisits } from "@/features/visitors/visitors";
import { api, call } from "@/lib/api/client";
import { formatDateTime, formatDay, formatMoney } from "@/lib/format";
import {
  decides,
  maintains,
  navigation,
  onlyGuard,
  onlyResident,
  onlyWorker,
} from "@/lib/navigation";
import { gateGoesOn, useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";
import { useQuery } from "@tanstack/react-query";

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
        title={`Hello, ${me.user.display_name}`}
        intro={
          links.length || me.mfa.needed
            ? `You are signed in to ${place}.`
            : `You are signed in to ${place}. This version has no screens for your role; you can manage your password and devices under “Your sign-in”.`
        }
      />
      <div className="space-y-8">
        {can("security.child_alert.manage") && gateGoesOn(me) && <InDanger />}
        {can("visitor.pass.create") && <AtTheGate />}
        {/* The parts say by themselves whether there is something. Without any, the heading goes too. */}
        <section aria-labelledby="for-you" className="not-has-[li]:hidden">
          <h2 id="for-you" className="mb-3">
            For you
          </h2>
          <Panel>
            <ul className="divide-y divide-border">
              {can("security.material.approve") && <ThingsToDecide />}
              {decides(can) && <Waiting />}
              {can("security.override.review") && <InsideTooLong />}
              {can("security.override.review") && <ToReview />}
              {can("maintenance.ticket.create") && onlyResident(me) && <ToConfirm />}
              {maintains(can) && <MaintenanceWork />}
              {me.roles.includes("resident") && can("finance.invoice.view") && <ToPay />}
              {can("club.club.view") && <ClubDues />}
              {can("visitor.pass.create") && <MyParcels />}
              <NewMessages />
            </ul>
          </Panel>
        </section>
        <QuickActions />
        <div className="grid items-start gap-8 lg:grid-cols-2">
          {can("property.unit.view") && onlyResident(me) && <MyUnits />}
          {can("society.notice.view") && <LatestNotices />}
          {can("society.committee.view") && <NextMeetings />}
          {can("club.club.view") && <WhereYouWork />}
          {can("property.move_request.create") && <OpenRequests />}
        </div>
      </div>
    </>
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
      Emergency: call or raise an alarm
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
      <span
        aria-hidden
        className={`grid size-10 shrink-0 place-items-center rounded-lg ${attention ? "bg-warning-soft text-foreground ring-1 ring-warning" : "bg-primary-soft text-primary"}`}
      >
        <Icon className="size-5" />
      </span>
      <p className="min-w-0 flex-1">{children}</p>
    </li>
  );
}

/** What residents come for most. */
function QuickActions() {
  const { me, can } = useCurrent();
  const clubs = useClubs();
  if (!onlyResident(me)) return null;
  const actions: [string, string, LucideIcon, boolean][] = [
    ["/visitors?invite=1", "Invite somebody", UserRoundPlus, can("visitor.pass.create")],
    ["/maintenance?new=1", "Ask for a repair", Wrench, can("maintenance.ticket.create")],
    ["/clubs", "Book in a club", CalendarPlus, !!clubs.data?.length],
    ["/documents", "Read the rules", FileText, can("documents.document.view")],
  ];
  const shown = actions.filter(([, , , may]) => may);
  if (shown.length === 0) return null;
  return (
    <ul className="grid grid-cols-2 gap-3 lg:grid-cols-4">
      {shown.map(([href, words, Icon]) => (
        <li key={href}>
          <Link
            href={href}
            onPointerMove={(event) => {
              const box = event.currentTarget.getBoundingClientRect();
              event.currentTarget.style.setProperty("--x", `${event.clientX - box.left}px`);
              event.currentTarget.style.setProperty("--y", `${event.clientY - box.top}px`);
            }}
            className="spotlight flex h-full min-h-24 flex-col justify-between gap-3 rounded-xl border border-border bg-card p-4 font-medium shadow-xs hover:border-primary"
          >
            <Icon aria-hidden className="size-6 text-primary" />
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
      Somebody wants to take this out of the gate:{" "}
      <Link href={`/material/${pass.id}`} className="link">
        {pass.items}
      </Link>
      {pass.unit_code && `, ${pass.unit_code}`}
    </Item>
  ));
}

function InsideTooLong() {
  const visits = useVisits({ too_long: true });
  const count = visits.data?.length ?? 0;
  if (count === 0) return null;
  return (
    <Item Icon={Clock} attention>
      <Link href="/visitors?too_long=1" className="link">
        {visits.hasNextPage ? "More than " : ""}
        {count === 1 ? "1 visitor is" : `${count} visitors are`} inside for a long time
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
    <Section title="Waiting at the gate">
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
                    `for ${visit.unit_code}`,
                    `since ${atTime(visit.created_at)}`,
                  ].join(", ")}
                </span>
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
        {count === 1 ? "1 parcel waits" : `${count} parcels wait`} for you at the gate
      </Link>
    </Item>
  );
}

function ToPay() {
  const dues = useDues({ mine: true });
  if (!dues.data?.due_minor) return null;
  const { due_minor, overdue_minor, currency } = dues.data;
  return (
    <Item Icon={ReceiptText} attention={overdue_minor > 0}>
      <Link href="/my-bills" className="link">
        {formatMoney(due_minor, currency)} to pay
      </Link>{" "}
      for your unit
      {overdue_minor > 0 && `, of which ${formatMoney(overdue_minor, currency)} is late`}
    </Item>
  );
}

function ClubDues() {
  const clubs = useClubs();
  return clubs.data?.map(
    ({ id, name, currency, membership: m }) =>
      !!m?.open_minor && (
        <Item key={id} Icon={ReceiptText} attention={m.blocked}>
          <Link href={`/club-memberships/${m.id}`} className="link">
            {formatMoney(m.open_minor, currency)} to pay
          </Link>{" "}
          to {name}
          {m.blocked && ", and no new bookings until then"}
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
    <Section title="Where you work">
      <Panel>
        <ul className="divide-y divide-border">
          {works.map((club) => (
            <li key={club.id} className="px-4 py-3">
              <Link href={clubDesk(club)} className="link">
                {club.name}
              </Link>
            </li>
          ))}
        </ul>
      </Panel>
    </Section>
  );
}

function ToConfirm() {
  const tickets = useTickets("open");
  const done = tickets.data?.filter((ticket) => ticket.status === "done") ?? [];
  return done.map((ticket) => (
    <Item key={ticket.id} Icon={Wrench} attention>
      Is this solved?{" "}
      <Link href={`/maintenance/${ticket.id}`} className="link">
        {ticket.title}
      </Link>
    </Item>
  ));
}

function MaintenanceWork() {
  const { me, can } = useCurrent();
  const work = useWork();
  const rows = work.data ?? [];
  const some = [
    [rows.filter((t) => can("maintenance.ticket.assign") && t.status === "open"), "for nobody yet"],
    [rows.filter((t) => t.assignee_id === me.user.id && t.status !== "done"), "for you"],
    [rows.filter((t) => t.late && t.status !== "done"), "late"],
  ] as const;
  const words = some
    .filter(([tickets]) => tickets.length > 0)
    .map(([tickets, what]) => `${tickets.length} ${what}`);
  if (words.length === 0) return null;
  return (
    <Item Icon={Wrench} attention>
      <Link href="/work" className="link">
        Maintenance work
      </Link>
      : {words.join(", ")}
    </Item>
  );
}

function ToReview() {
  const events = useGateEvents(true);
  const count = events.data?.length ?? 0;
  if (count === 0) return null;
  const more = events.hasNextPage ? "More than " : "";
  return (
    <Item Icon={ClipboardCheck} attention>
      <Link href="/gate-log" className="link">
        {more}
        {count === 1
          ? "1 exception at the gates waits"
          : `${count} exceptions at the gates wait`}{" "}
        for a review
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
        {unread === 1 ? "1 new message" : `${unread} new messages`}
      </Link>
    </Item>
  );
}

function Waiting() {
  const approvals = useApprovals();
  const count = approvals.data?.filter((approval) => approval.can_decide).length ?? 0;
  if (count === 0) return null;
  const more = approvals.hasNextPage ? "More than " : "";
  return (
    <Item Icon={BadgeCheck} attention>
      <Link href="/approvals" className="link">
        {more}
        {count === 1 ? "1 decision waits" : `${count} decisions wait`} for you
      </Link>
    </Item>
  );
}

function LatestNotices() {
  const notices = useNotices();
  return (
    <Section
      title="Notices"
      action={
        <Link href="/notices" className="link">
          All notices
        </Link>
      }
    >
      <Loaded query={notices}>
        {(rows) => {
          const latest = rows.filter((notice) => notice.status === "published").slice(0, 5);
          return (
            <Panel>
              {latest.length === 0 ? (
                <Empty>There are no notices at the moment.</Empty>
              ) : (
                <NoticeList rows={latest} />
              )}
            </Panel>
          );
        }}
      </Loaded>
    </Section>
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
    <Section title="Next meetings">
      <Panel>
        <ul className="divide-y divide-border">
          {next.map((meeting) => (
            <li key={meeting.id} className="px-4 py-3">
              <Link href={`/meetings/${meeting.id}`} className="link">
                {meeting.title}
              </Link>
              <p className="text-sm text-muted-foreground">{formatDateTime(meeting.starts_at)}</p>
            </li>
          ))}
        </ul>
      </Panel>
    </Section>
  );
}

function OpenRequests() {
  const { me } = useCurrent();
  const requests = useRequests();
  const waiting = requests.data?.filter((request) => request.status === "pending");
  // Someone who also works in the office finds the requests of others under “Approvals”.
  if (!waiting?.length || !onlyResident(me)) return null;
  return (
    <Section title="Waiting for the office">
      <Panel>
        <ul className="divide-y divide-border">
          {waiting.map((request) => (
            <li key={request.id} className="px-4 py-3">
              <Link href={`/requests/${request.id}`} className="link">
                {requestKinds[request.kind]}
              </Link>
              <p className="text-sm text-muted-foreground">
                {request.unit_code}, planned for {formatDay(request.planned_on)}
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
    <Section title="Your units">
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
