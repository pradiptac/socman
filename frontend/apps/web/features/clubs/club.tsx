"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { Checks, FormDialog, Input, TextArea } from "@/components/forms";
import {
  buttonLook,
  Badge,
  Button,
  Empty,
  Facts,
  Loaded,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { api, call, type Club, type ClubFacility, type ClubPlan } from "@/lib/api/client";
import { optionalText } from "@/lib/forms";
import { formatDateTime, formatDay, formatMoney } from "@/lib/format";
import { count, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useOpenNew } from "@/lib/use-open-new";

import { BookingList } from "./booking-list";
import { ShowCard } from "./card";
import { useBookings, useClubEvents, useFacilities, usePlans } from "./data";
import { InClub } from "./frame";
import { cancelRules, openingTimes, planKinds, planPrice, standing } from "./words";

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
            <Section title={t("What is there")}>
              <Loaded query={facilities}>
                {(rows) => <Places club={club} rows={rows.filter((f) => f.status === "active")} />}
              </Loaded>
            </Section>
            <NextEvents club={club} />
            <Section title={t("Good to know")}>
              <Panel className="space-y-4 p-6">
                <p className="max-w-prose">{cancelRules(club)}</p>
                <p className="max-w-prose">
                  {t(
                    "Bills are due after {value}. A bill that is {value2} late stops new bookings until it is paid.",
                    {
                      value: count(club.due_days, "day", "days"),
                      value2: count(club.block_after_days, "day", "days"),
                    },
                  )}
                </p>
                {club.contact && <Facts items={[[t("Contact"), club.contact]]} />}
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
            {t("Your membership")}
          </Link>{" "}
          <Badge attention={attention}>{words}</Badge>
        </h2>
        <p>
          {[m.plan_name, m.number && t("number {number}", { number: m.number })]
            .filter(Boolean)
            .join(", ")}
          {m.last_day && t(". It runs until {last_day}.", { last_day: formatDay(m.last_day) })}
        </p>
        {m.open_minor > 0 && (
          <p>
            <Link href={`/club-memberships/${m.id}`} className="link">
              {t("{open_minor} to pay", { open_minor: formatMoney(m.open_minor, club.currency) })}
            </Link>
          </p>
        )}
      </div>
      {m.state === "current" && (
        <div className="flex flex-wrap gap-3">
          <Button onClick={() => setCard(true)}>{t("Show your card")}</Button>
          <Link href={`/clubs/${club.id}/book`} className={buttonLook("primary")}>
            {t("Book a place")}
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
    <Section title={t("Become a member")}>
      <Loaded query={plans}>
        {(rows) => {
          const offered = rows.filter((row) => row.status === "active");
          return (
            <Panel>
              {offered.length === 0 && <Empty>{t("The club has no plans yet.")}</Empty>}
              <ul className="divide-y divide-border">
                {offered.map((row) => (
                  <li
                    key={row.id}
                    className="flex flex-wrap items-center justify-between gap-x-8 gap-y-3 px-4 py-4 sm:px-6"
                  >
                    <div className="max-w-prose">
                      <h3 className="text-lg font-semibold">{row.name}</h3>
                      <p>{planPrice(row, club.currency)}</p>
                      <p className="text-sm text-muted-foreground">
                        {row.description ?? planKinds[row.kind]}
                        {row.max_people > 1 &&
                          " " + t("At most {max_people} people.", { max_people: row.max_people })}
                      </p>
                    </div>
                    {mayApply && (
                      <Button onClick={() => setPlan(row)}>
                        {t("Ask to join")}
                        <span className="sr-only"> {t("with {name}", { name: row.name })}</span>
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
      title={t("Join {name}", { name: club.name })}
      schema={applyForm.refine((values) => !company || values.company, {
        path: ["company"],
        message: t("Enter the name of the company."),
      })}
      defaults={{ resident_ids: [], company: "", note: "" }}
      save={t("Ask to join")}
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
            {t(
              "{name}: {value}. The club decides about your request. You get the first bill once you are a member.",
              { name: plan.name, value: planPrice(plan, club.currency) },
            )}
          </p>
          {company && <Input form={form} name="company" label={t("Name of the company")} />}
          {plan.max_people > 1 && others.length > 0 && (
            <Checks
              form={form}
              name="resident_ids"
              label={t("Who joins with you")}
              hint={t("At most {max_people} people, you included. You can change this later.", {
                max_people: plan.max_people,
              })}
              options={others.map((person) => [person.id, person.name])}
            />
          )}
          <TextArea
            form={form}
            name="note"
            label={t("Anything the club should know (optional)")}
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
      title={t("Your bookings")}
      action={
        <Link href={`/club-memberships/${club.membership!.id}`} className="link">
          {t("Earlier ones too")}
        </Link>
      }
    >
      <Loaded query={bookings}>
        {(rows) => <BookingList rows={rows} empty={t("Nothing is booked at the moment.")} />}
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
      ? t("Free for members")
      : `${formatMoney(item.price_minor, currency)}${item.whole ? "" : " " + t("a person")}`,
    item.max_guests > 0 &&
      (item.guest_fee_minor === 0
        ? t("guests free")
        : t("{guest_fee_minor} for each guest", {
            guest_fee_minor: formatMoney(item.guest_fee_minor, currency),
          })),
  ]
    .filter(Boolean)
    .join(", ");

function Places({ club, rows }: { club: Club; rows: ClubFacility[] }) {
  if (rows.length === 0) {
    return (
      <Panel>
        <Empty>{t("Nothing can be booked here yet.")}</Empty>
      </Panel>
    );
  }
  return (
    <Panel>
      <ul className="divide-y divide-border">
        {rows.map((facility) => (
          <li key={facility.id} className="grid gap-x-8 gap-y-1 px-4 py-4 sm:grid-cols-2 sm:px-6">
            <div>
              <h3 className="text-lg font-semibold">
                <Link href={`/clubs/${club.id}/facilities/${facility.id}`} className="link">
                  {facility.name}
                </Link>
              </h3>
              {facility.description && <p>{facility.description}</p>}
              <p className="text-sm text-muted-foreground">{priceWords(facility, club.currency)}</p>
            </div>
            <OpeningTimes facility={facility} />
          </li>
        ))}
      </ul>
    </Panel>
  );
}

export function OpeningTimes({ facility }: { facility: ClubFacility }) {
  if (facility.hours.length === 0)
    return <p className="text-muted-foreground">{t("No opening hours yet.")}</p>;
  return (
    <dl className="self-center">
      {openingTimes(facility.hours).map(([days, times]) => (
        <div key={days} className="flex flex-wrap gap-x-4">
          <dt className="min-w-40 text-muted-foreground">{days}</dt>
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
    <Section title={t("Next events and classes")}>
      <Panel>
        <ul className="divide-y divide-border">
          {next.map((event) => (
            <li key={event.id} className="flex flex-wrap justify-between gap-x-8 px-4 py-3 sm:px-6">
              <Link href={`/club-events/${event.id}`} className="link">
                {event.title}
              </Link>
              <span className="text-muted-foreground">{formatDateTime(event.next_at!)}</span>
            </li>
          ))}
        </ul>
      </Panel>
    </Section>
  );
}
