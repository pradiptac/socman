"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { Checks, FormDialog, Input, TextArea } from "@/components/forms";
import { Badge, Button, Empty, Facts, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { api, call, type Club, type ClubFacility, type ClubPlan } from "@/lib/api/client";
import { optionalText } from "@/lib/forms";
import { formatDateTime, formatDay, formatMoney } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useOpenNew } from "@/lib/use-open-new";

import { BookingList } from "./booking-list";
import { ShowCard } from "./card";
import { useBookings, useClubEvents, useFacilities, usePlans } from "./data";
import { InClub } from "./frame";
import { cancelRules, count, openingTimes, planKinds, planPrice, standing } from "./words";

/** The front door of a club: what it offers, and what the reader has there. */
export function ClubHome({ id }: { id: string }) {
  const { may } = useCurrent();
  const facilities = useFacilities(id);
  return (
    <InClub id={id}>
      {(club) => (
        <>
          <PageHeader title={club.name} intro={club.description} />
          <div className="space-y-10">
            {club.membership ? (
              <YourMembership club={club} membership={club.membership} />
            ) : (
              club.status === "active" && (
                <Plans club={club} mayApply={may("club.membership.apply")} />
              )
            )}
            {club.membership?.state === "current" && <NextBookings club={club} />}
            <Section title="What is there">
              <Loaded query={facilities}>
                {(rows) => <Places club={club} rows={rows.filter((f) => f.status === "active")} />}
              </Loaded>
            </Section>
            <NextEvents club={club} />
            <Section title="Good to know">
              <Panel className="space-y-4 p-6">
                <p className="max-w-prose">{cancelRules(club)}</p>
                <p className="max-w-prose">
                  Bills are due after {count(club.due_days, "day", "days")}. A bill that is{" "}
                  {count(club.block_after_days, "day", "days")} late stops new bookings until it is
                  paid.
                </p>
                {club.contact && <Facts items={[["Contact", club.contact]]} />}
              </Panel>
            </Section>
          </div>
        </>
      )}
    </InClub>
  );
}

function YourMembership({
  club,
  membership: m,
}: {
  club: Club;
  membership: NonNullable<Club["membership"]>;
}) {
  const [card, setCard] = useState(false);
  const [words, attention] = standing(m);
  return (
    <Panel className="flex flex-wrap items-center justify-between gap-x-8 gap-y-5 p-6">
      <div className="space-y-1">
        <h2>
          <Link href={`/club-memberships/${m.id}`} className="link">
            Your membership
          </Link>{" "}
          <Badge attention={attention}>{words}</Badge>
        </h2>
        <p>
          {[m.plan_name, m.number && `number ${m.number}`].filter(Boolean).join(", ")}
          {m.last_day && `. It runs until ${formatDay(m.last_day)}.`}
        </p>
        {m.open_minor > 0 && (
          <p>
            <Link href={`/club-memberships/${m.id}`} className="link">
              {formatMoney(m.open_minor, club.currency)} to pay
            </Link>
          </p>
        )}
      </div>
      {m.state === "current" && (
        <div className="flex flex-wrap gap-3">
          <Button onClick={() => setCard(true)}>Show your card</Button>
          <Link
            href={`/clubs/${club.id}/book`}
            className="inline-flex min-h-11 items-center rounded-md bg-accent px-4 font-medium text-white hover:brightness-125"
          >
            Book a place
          </Link>
        </div>
      )}
      {card && (
        <ShowCard
          person={{ id: m.person_id, name: m.name, you: true }}
          clubName={club.name}
          onClose={() => setCard(false)}
        />
      )}
    </Panel>
  );
}

function Plans({ club, mayApply }: { club: Club; mayApply: boolean }) {
  const plans = usePlans(club.id);
  const openNew = useOpenNew();
  const [plan, setPlan] = useState<ClubPlan>();
  return (
    <Section title="Become a member">
      <Loaded query={plans}>
        {(rows) => {
          const offered = rows.filter((row) => row.status === "active");
          return (
            <Panel>
              {offered.length === 0 && <Empty>The club has no plans yet.</Empty>}
              <ul className="divide-y divide-line">
                {offered.map((row) => (
                  <li
                    key={row.id}
                    className="flex flex-wrap items-center justify-between gap-x-8 gap-y-3 px-4 py-4 sm:px-6"
                  >
                    <div className="max-w-prose">
                      <h3 className="text-lg font-semibold">{row.name}</h3>
                      <p>{planPrice(row, club.currency)}</p>
                      <p className="text-sm text-muted">
                        {row.description ?? planKinds[row.kind]}
                        {row.max_people > 1 && ` At most ${row.max_people} people.`}
                      </p>
                    </div>
                    {mayApply && (
                      <Button onClick={() => setPlan(row)}>
                        Ask to join<span className="sr-only"> with {row.name}</span>
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
            </Panel>
          );
        }}
      </Loaded>
      {plan && (
        <Apply
          club={club}
          plan={plan}
          onClose={() => setPlan(undefined)}
          onDone={(id) => openNew(`/club-memberships/${id}`)}
        />
      )}
    </Section>
  );
}

const applyForm = z.object({
  resident_ids: z.array(z.string()),
  company: optionalText(120),
  note: optionalText(500),
});

function Apply({
  club,
  plan,
  onClose,
  onDone,
}: {
  club: Club;
  plan: ClubPlan;
  onClose: () => void;
  onDone: (id: string) => void;
}) {
  const home = useQuery({
    queryKey: ["club-household", club.id],
    queryFn: async () =>
      (await call(api.GET("/clubs/{clubId}/household", { params: { path: { clubId: club.id } } })))
        .data,
  });
  const others = home.data?.filter((person) => !person.you) ?? [];
  const company = plan.kind === "corporate";
  return (
    <FormDialog
      title={`Join ${club.name}`}
      schema={applyForm.refine((values) => !company || values.company, {
        path: ["company"],
        message: "Enter the name of the company.",
      })}
      defaults={{ resident_ids: [], company: "", note: "" }}
      save="Ask to join"
      onClose={onClose}
      onSave={async (values, key) => {
        const { data } = await call(
          api.POST("/clubs/{clubId}/applications", {
            params: { path: { clubId: club.id }, header: { "Idempotency-Key": key } },
            body: { ...values, plan_id: plan.id },
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <p>
            {plan.name}: {planPrice(plan, club.currency)}. The club decides about your request. You
            get the first bill once you are a member.
          </p>
          {company && <Input form={form} name="company" label="Name of the company" />}
          {plan.max_people > 1 && others.length > 0 && (
            <Checks
              form={form}
              name="resident_ids"
              label="Who joins with you"
              hint={`At most ${plan.max_people} people, you included. You can change this later.`}
              options={others.map((person) => [person.id, person.name])}
            />
          )}
          <TextArea
            form={form}
            name="note"
            label="Anything the club should know (optional)"
            rows={3}
          />
        </>
      )}
    </FormDialog>
  );
}

function NextBookings({ club }: { club: Club }) {
  const bookings = useBookings(club.id, { mine: true });
  return (
    <Section
      title="Your bookings"
      action={
        <Link href={`/club-memberships/${club.membership!.id}`} className="link">
          Earlier ones too
        </Link>
      }
    >
      <Loaded query={bookings}>
        {(rows) => <BookingList rows={rows} empty="Nothing is booked at the moment." />}
      </Loaded>
    </Section>
  );
}

export const priceWords = (
  item: Pick<ClubFacility, "price_minor" | "guest_fee_minor" | "max_guests"> & { whole?: boolean },
  currency: string,
) =>
  [
    item.price_minor === 0
      ? "Free for members"
      : `${formatMoney(item.price_minor, currency)}${item.whole ? "" : " a person"}`,
    item.max_guests > 0 &&
      (item.guest_fee_minor === 0
        ? "guests free"
        : `${formatMoney(item.guest_fee_minor, currency)} for each guest`),
  ]
    .filter(Boolean)
    .join(", ");

function Places({ club, rows }: { club: Club; rows: ClubFacility[] }) {
  if (rows.length === 0) {
    return (
      <Panel>
        <Empty>Nothing can be booked here yet.</Empty>
      </Panel>
    );
  }
  return (
    <Panel>
      <ul className="divide-y divide-line">
        {rows.map((facility) => (
          <li key={facility.id} className="grid gap-x-8 gap-y-1 px-4 py-4 sm:grid-cols-2 sm:px-6">
            <div>
              <h3 className="text-lg font-semibold">
                <Link href={`/clubs/${club.id}/facilities/${facility.id}`} className="link">
                  {facility.name}
                </Link>
              </h3>
              {facility.description && <p>{facility.description}</p>}
              <p className="text-sm text-muted">{priceWords(facility, club.currency)}</p>
            </div>
            <OpeningTimes facility={facility} />
          </li>
        ))}
      </ul>
    </Panel>
  );
}

export function OpeningTimes({ facility }: { facility: ClubFacility }) {
  if (facility.hours.length === 0) return <p className="text-muted">No opening hours yet.</p>;
  return (
    <dl className="self-center">
      {openingTimes(facility.hours).map(([days, times]) => (
        <div key={days} className="flex flex-wrap gap-x-4">
          <dt className="min-w-40 text-muted">{days}</dt>
          <dd className="tabular-nums">{times}</dd>
        </div>
      ))}
    </dl>
  );
}

function NextEvents({ club }: { club: Club }) {
  const events = useClubEvents(club.id);
  const next = events.data?.filter((event) => event.next_at).slice(0, 3) ?? [];
  if (next.length === 0) return null;
  return (
    <Section title="Next events and classes">
      <Panel>
        <ul className="divide-y divide-line">
          {next.map((event) => (
            <li key={event.id} className="flex flex-wrap justify-between gap-x-8 px-4 py-3 sm:px-6">
              <Link href={`/club-events/${event.id}`} className="link">
                {event.title}
              </Link>
              <span className="text-muted">{formatDateTime(event.next_at!)}</span>
            </li>
          ))}
        </ul>
      </Panel>
    </Section>
  );
}
