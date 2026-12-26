"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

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
      <div className="space-y-10">
        {can("security.child_alert.manage") && gateGoesOn(me) && <InDanger />}
        {can("visitor.pass.create") && <AtTheGate />}
        <NewMessages />
        {can("visitor.pass.create") && <MyParcels />}
        {can("security.material.approve") && <ThingsToDecide />}
        {can("security.override.review") && <InsideTooLong />}
        {can("maintenance.ticket.create") && onlyResident(me) && <ToConfirm />}
        {me.roles.includes("resident") && can("finance.invoice.view") && <ToPay />}
        {maintains(can) && <MaintenanceWork />}
        {can("club.club.view") && <InClubs />}
        {can("security.override.review") && <ToReview />}
        {decides(can) && <Waiting />}
        {can("property.unit.view") && onlyResident(me) && <MyUnits />}
        {can("society.notice.view") && <LatestNotices />}
        {can("society.committee.view") && <NextMeetings />}
        {can("property.move_request.create") && <OpenRequests />}
      </div>
    </>
  );
}

/** Always in the same place, so that nobody has to look for it. */
function InDanger() {
  return (
    <Link
      href="/safety"
      className="flex min-h-14 items-center justify-center rounded-md bg-danger px-6 text-lg font-semibold text-white hover:brightness-110 sm:inline-flex"
    >
      Emergency: call or raise an alarm
    </Link>
  );
}

/** Things that somebody wants to take out now. Each of them opens on its own screen. */
function ThingsToDecide() {
  const passes = useMaterial();
  const waiting = passes.data?.filter((pass) => pass.status === "waiting") ?? [];
  return waiting.map((pass) => (
    <p key={pass.id} className="rounded-md border-l-4 border-marigold bg-marigold-soft px-4 py-3">
      Somebody wants to take this out of the gate:{" "}
      <Link href={`/material/${pass.id}`} className="link">
        {pass.items}
      </Link>
      {pass.unit_code && `, ${pass.unit_code}`}
    </p>
  ));
}

function InsideTooLong() {
  const visits = useVisits({ too_long: true });
  const count = visits.data?.length ?? 0;
  if (count === 0) return null;
  return (
    <p className="rounded-md border-l-4 border-marigold bg-marigold-soft px-4 py-3">
      <Link href="/visitors?too_long=1" className="link">
        {visits.hasNextPage ? "More than " : ""}
        {count === 1 ? "1 visitor is" : `${count} visitors are`} inside for a long time
      </Link>
    </p>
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
      <Panel>
        <ul className="divide-y divide-line">
          {waiting.map((visit) => (
            <li key={visit.id} className="space-y-3 border-l-4 border-marigold px-4 py-4">
              <p>
                <Link href={`/visits/${visit.id}`} className="link text-xl">
                  {visit.visitor_name}
                </Link>
                <span className="block text-muted">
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
    <p className="rounded-md border-l-4 border-accent bg-white px-4 py-3">
      <Link href="/parcels" className="link">
        {count === 1 ? "1 parcel waits" : `${count} parcels wait`} for you at the gate
      </Link>
    </p>
  );
}

function ToPay() {
  const dues = useDues({ mine: true });
  if (!dues.data?.due_minor) return null;
  const { due_minor, overdue_minor, currency } = dues.data;
  return (
    <p
      className={`rounded-md border-l-4 px-4 py-3 ${overdue_minor > 0 ? "border-marigold bg-marigold-soft" : "border-accent bg-white"}`}
    >
      <Link href="/my-bills" className="link">
        {formatMoney(due_minor, currency)} to pay
      </Link>{" "}
      for your unit
      {overdue_minor > 0 && `, of which ${formatMoney(overdue_minor, currency)} is late`}
    </p>
  );
}

/** What the reader owes to a club, and the way to the club where they work. */
function InClubs() {
  const clubs = useClubs();
  const rows = clubs.data ?? [];
  const works = rows.filter((club) =>
    club.can.some((permission) => permission.startsWith("club.")),
  );
  return (
    <>
      {rows.map(
        ({ id, name, currency, membership: m }) =>
          !!m?.open_minor && (
            <p
              key={id}
              className={`rounded-md border-l-4 px-4 py-3 ${m.blocked ? "border-marigold bg-marigold-soft" : "border-accent bg-white"}`}
            >
              <Link href={`/club-memberships/${m.id}`} className="link">
                {formatMoney(m.open_minor, currency)} to pay
              </Link>{" "}
              to {name}
              {m.blocked && ", and no new bookings until then"}
            </p>
          ),
      )}
      {works.length > 0 && (
        <Section title="Where you work">
          <Panel>
            <ul className="divide-y divide-line">
              {works.map((club) => (
                <li key={club.id} className="px-4 py-3">
                  <Link href={clubDesk(club)} className="link text-lg">
                    {club.name}
                  </Link>
                </li>
              ))}
            </ul>
          </Panel>
        </Section>
      )}
    </>
  );
}

function ToConfirm() {
  const tickets = useTickets("open");
  const done = tickets.data?.filter((ticket) => ticket.status === "done") ?? [];
  return done.map((ticket) => (
    <p key={ticket.id} className="rounded-md border-l-4 border-marigold bg-marigold-soft px-4 py-3">
      Is this solved?{" "}
      <Link href={`/maintenance/${ticket.id}`} className="link">
        {ticket.title}
      </Link>
    </p>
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
    <p className="rounded-md border-l-4 border-marigold bg-marigold-soft px-4 py-3">
      <Link href="/work" className="link">
        Maintenance work
      </Link>
      : {words.join(", ")}
    </p>
  );
}

function ToReview() {
  const events = useGateEvents(true);
  const count = events.data?.length ?? 0;
  if (count === 0) return null;
  const more = events.hasNextPage ? "More than " : "";
  return (
    <p className="rounded-md border-l-4 border-marigold bg-marigold-soft px-4 py-3">
      <Link href="/gate-log" className="link">
        {more}
        {count === 1
          ? "1 exception at the gates waits"
          : `${count} exceptions at the gates wait`}{" "}
        for a review
      </Link>
    </p>
  );
}

function NewMessages() {
  const unread = useUnread();
  if (unread === 0) return null;
  return (
    <p className="rounded-md border-l-4 border-accent bg-white px-4 py-3">
      <Link href="/messages" className="link">
        {unread === 1 ? "1 new message" : `${unread} new messages`}
      </Link>
    </p>
  );
}

function Waiting() {
  const approvals = useApprovals();
  const count = approvals.data?.filter((approval) => approval.can_decide).length ?? 0;
  if (count === 0) return null;
  const more = approvals.hasNextPage ? "More than " : "";
  return (
    <p className="rounded-md border-l-4 border-marigold bg-marigold-soft px-4 py-3">
      <Link href="/approvals" className="link">
        {more}
        {count === 1 ? "1 decision waits" : `${count} decisions wait`} for you
      </Link>
    </p>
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
        <ul className="divide-y divide-line">
          {next.map((meeting) => (
            <li key={meeting.id} className="px-4 py-3">
              <Link href={`/meetings/${meeting.id}`} className="link">
                {meeting.title}
              </Link>
              <p className="text-sm text-muted">{formatDateTime(meeting.starts_at)}</p>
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
        <ul className="divide-y divide-line">
          {waiting.map((request) => (
            <li key={request.id} className="px-4 py-3">
              <Link href={`/requests/${request.id}`} className="link">
                {requestKinds[request.kind]}
              </Link>
              <p className="text-sm text-muted">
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
          <ul className="grid gap-3 sm:grid-cols-2">
            {rows.map((unit) => (
              <li key={unit.id}>
                <Panel className="px-4 py-3">
                  <Link href={`/units/${unit.id}`} className="link text-xl">
                    {unit.code}
                  </Link>
                  <p className="text-muted">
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
