"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import {
  ActionDialog,
  Done,
  FormDialog,
  Input,
  ReasonDialog,
  Select,
  TextArea,
} from "@/components/forms";
import {
  Badge,
  Button,
  Facts,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import {
  api,
  call,
  type ClubHappening,
  type ClubMembership,
  type ClubPerson,
} from "@/lib/api/client";
import { day, optionalDay, text } from "@/lib/forms";
import { formatDateTime, formatDay, formatMoney, today } from "@/lib/format";
import { count, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { BillTable } from "./bills";
import { BookingList } from "./booking-list";
import { ShowCard } from "./card";
import { useBookings, useMembership, usePlans } from "./data";
import { InClub, useMayIn } from "./frame";
import { PeopleFields, type NewPerson } from "./people-fields";
import { happened, planKinds, planPrice, standing } from "./words";

type Open =
  | { name: "approve" | "decline" | "withdraw" | "renew" | "people" | "suspend" | "resume" }
  | { name: "end" | "lenient" }
  | { name: "card"; person: ClubPerson };

export function MembershipDetails({ id }: { id: string }) {
  const { may } = useCurrent();
  const query = useMembership(id);
  const mayHere = useMayIn(query.data);
  const { open, done, show, close, finish } = useDialogs<Open>();
  const params = { path: { clubMembershipId: id } };
  return (
    <Loaded query={query}>
      {(m) => {
        const office = mayHere("club.membership.manage");
        const main = may("club.membership.apply") && m.people.some((p) => p.you && p.is_main);
        const live = ["current", "not_started", "expired"].includes(m.state);
        const over = ["ended", "declined", "withdrawn"].includes(m.state);
        const [words, attention] = standing(m);
        const last = m.terms[0];
        return (
          <InClub id={m.club_id}>
            {() => (
              <>
                <PageHeader
                  title={m.mine ? t("Your membership") : m.name}
                  intro={[
                    m.number ? t("Member {number}", { number: m.number }) : t("Not a member yet"),
                    m.company,
                    m.plan_name,
                  ]
                    .filter(Boolean)
                    .join(", ")}
                  action={
                    <div className="flex flex-wrap gap-3">
                      {m.state === "applied" && main && !office && (
                        <Button onClick={() => show({ name: "withdraw" })}>
                          {t("Take it back")}
                        </Button>
                      )}
                      {m.state === "applied" && office && (
                        <>
                          <Button onClick={() => show({ name: "decline" })}>
                            {t("Turn down")}
                          </Button>
                          <Button variant="primary" onClick={() => show({ name: "approve" })}>
                            {t("Accept as a member")}
                          </Button>
                        </>
                      )}
                      {office && (live || m.state === "suspended") && (
                        <Button onClick={() => show({ name: "end" })}>{t("End it")}</Button>
                      )}
                      {office && live && (
                        <Button onClick={() => show({ name: "suspend" })}>{t("Suspend")}</Button>
                      )}
                      {office && m.state === "suspended" && (
                        <Button variant="primary" onClick={() => show({ name: "resume" })}>
                          {t("Make it active again")}
                        </Button>
                      )}
                      {(office || main) && m.renewable && (
                        <Button variant="primary" onClick={() => show({ name: "renew" })}>
                          {t("Renew")}
                        </Button>
                      )}
                    </div>
                  }
                />
                <Done message={done} />
                <div className="space-y-10">
                  <Panel className="space-y-5 p-6">
                    <Facts
                      items={[
                        [
                          t("Status"),
                          <Badge key="s" attention={attention}>
                            {words}
                          </Badge>,
                        ],
                        [t("For"), planKinds[m.plan_kind]],
                        ...((last ? [[t("Runs until"), formatDay(last.ends_on)]] : []) as [
                          string,
                          string,
                        ][]),
                        [t("To pay"), formatMoney(m.open_minor, m.currency)],
                      ]}
                    />
                    <State m={m} />
                    {m.blocked && mayHere("club.booking.approve") && (
                      <Button onClick={() => show({ name: "lenient" })}>
                        {t("Let them book anyway")}
                      </Button>
                    )}
                    {m.note && (
                      <div>
                        <h2 className="text-lg">
                          {m.mine ? t("What you wrote") : t("What they wrote")}
                        </h2>
                        <Prose>{m.note}</Prose>
                      </div>
                    )}
                  </Panel>
                  <Section
                    title={t("People")}
                    action={
                      (office || main) &&
                      !over &&
                      m.max_people > 1 && (
                        <Button onClick={() => show({ name: "people" })}>
                          {t("Change people")}
                        </Button>
                      )
                    }
                  >
                    <Panel>
                      <ul className="divide-y divide-border">
                        {m.people.map((person) => (
                          <li
                            key={person.id}
                            className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-2 sm:px-6"
                          >
                            <span>
                              <span className="font-medium">{person.name}</span>
                              {person.you && (
                                <span className="text-muted-foreground"> {t("(you)")}</span>
                              )}
                              {person.is_main && m.people.length > 1 && (
                                <span className="text-muted-foreground">
                                  {t(", responsible for the others")}
                                </span>
                              )}
                              {(person.email || person.phone) && (
                                <span className="block text-sm break-all text-muted-foreground">
                                  {[person.email, person.phone].filter(Boolean).join(", ")}
                                </span>
                              )}
                            </span>
                            {(live || m.state === "suspended") &&
                              (person.you || main || office) && (
                                <Button
                                  variant="quiet"
                                  onClick={() => show({ name: "card", person })}
                                >
                                  {t("Card")}
                                  <span className="sr-only">
                                    {" "}
                                    {t("of {name}", { name: person.name })}
                                  </span>
                                </Button>
                              )}
                          </li>
                        ))}
                      </ul>
                    </Panel>
                  </Section>
                  {m.number !== null && <Bookings m={m} />}
                  {m.number !== null && <Bills m={m} />}
                  <History rows={m.history} />
                </div>
                {open?.name === "card" && (
                  <ShowCard person={open.person} clubName={m.club_name} onClose={close} />
                )}
                {open?.name === "approve" && (
                  <FormDialog
                    title={t("Accept {name} as a member?", { name: m.name })}
                    schema={startForm}
                    defaults={{ starts_on: today() }}
                    save={t("Accept as a member")}
                    onClose={close}
                    onSave={async (body) => {
                      await call(
                        api.POST("/club-memberships/{clubMembershipId}/approve", { params, body }),
                      );
                      await finish(
                        t("{name} is a member now and got the first bill.", { name: m.name }),
                      );
                    }}
                  >
                    {(form) => (
                      <Input form={form} name="starts_on" type="date" label={t("First day")} />
                    )}
                  </FormDialog>
                )}
                {open?.name === "decline" && (
                  <ReasonDialog
                    title={t("Turn down {name}?", { name: m.name })}
                    confirm={t("Turn down")}
                    onClose={close}
                    onSave={async (reason) => {
                      await call(
                        api.POST("/club-memberships/{clubMembershipId}/decline", {
                          params,
                          body: { reason },
                        }),
                      );
                      await finish(t("The request was turned down."));
                    }}
                  />
                )}
                {open?.name === "withdraw" && (
                  <ActionDialog
                    title={t("Take back your request?")}
                    confirm={t("Take it back")}
                    onClose={close}
                    onSave={async () => {
                      await call(
                        api.POST("/club-memberships/{clubMembershipId}/withdraw", { params }),
                      );
                      await finish(t("Your request was taken back."));
                    }}
                  >
                    <p>{t("You can ask again later.")}</p>
                  </ActionDialog>
                )}
                {open?.name === "suspend" && (
                  <ReasonDialog
                    title={t("Suspend {name}?", { name: m.name })}
                    confirm={t("Suspend")}
                    onClose={close}
                    onSave={async (reason) => {
                      await call(
                        api.POST("/club-memberships/{clubMembershipId}/suspend", {
                          params,
                          body: { reason },
                        }),
                      );
                      await finish(t("The membership is suspended."));
                    }}
                  >
                    <p>
                      {t(
                        "Nobody on this membership can book or get in until you make it active again. Its last day stays the same.",
                      )}
                    </p>
                  </ReasonDialog>
                )}
                {open?.name === "resume" && (
                  <ActionDialog
                    title={t("Make the membership active again?")}
                    confirm={t("Make it active")}
                    tone="primary"
                    onClose={close}
                    onSave={async () => {
                      await call(
                        api.POST("/club-memberships/{clubMembershipId}/resume", { params }),
                      );
                      await finish(t("The membership is active again."));
                    }}
                  >
                    <p>{t("They can book and get in at once.")}</p>
                  </ActionDialog>
                )}
                {open?.name === "end" && (
                  <ReasonDialog
                    title={t("End the membership of {name}?", { name: m.name })}
                    confirm={t("End membership")}
                    onClose={close}
                    onSave={async (reason) => {
                      await call(
                        api.POST("/club-memberships/{clubMembershipId}/end", {
                          params,
                          body: { reason },
                        }),
                      );
                      await finish(t("The membership has ended."));
                    }}
                  >
                    <p>
                      {t(
                        "This cannot be undone. Their bookings are cancelled and taken off the bill. What they paid for the membership itself stays; to give some of it back, take it off its bill.",
                      )}
                    </p>
                  </ReasonDialog>
                )}
                {open?.name === "lenient" && (
                  <FormDialog
                    title={t("Let {name} book although a bill is late?", { name: m.name })}
                    schema={lenientForm}
                    defaults={{ until: today(), reason: "" }}
                    save={t("Let them book")}
                    onClose={close}
                    onSave={async (body) => {
                      await call(
                        api.POST("/club-memberships/{clubMembershipId}/lenient", { params, body }),
                      );
                      await finish(
                        t("They can book until {until}.", { until: formatDay(body.until) }),
                      );
                    }}
                  >
                    {(form) => (
                      <>
                        <Input form={form} name="until" type="date" label={t("Until")} />
                        <TextArea form={form} name="reason" label={t("Reason")} rows={3} />
                      </>
                    )}
                  </FormDialog>
                )}
                {open?.name === "renew" && <Renew m={m} onClose={close} onDone={finish} />}
                {open?.name === "people" && (
                  <ChangePeople m={m} office={office} onClose={close} onDone={finish} />
                )}
              </>
            )}
          </InClub>
        );
      }}
    </Loaded>
  );
}

const startForm = z.object({ starts_on: optionalDay });
const lenientForm = z.object({ until: day, reason: text(500) });

/** What the status means for the member, where that is not plain. */
function State({ m }: { m: ClubMembership }) {
  if (m.state === "applied") {
    return (
      <p>
        {m.mine
          ? t("The club has your request and will answer.")
          : t("This request waits for an answer.")}
      </p>
    );
  }
  if (m.blocked) {
    return (
      <Notice tone="warning">
        {t("A bill is late since {late_since}, so nothing new can be booked until it is paid.", {
          late_since: m.late_since && formatDay(m.late_since),
        })}
      </Notice>
    );
  }
  if (m.late_since) {
    return (
      <Notice tone="warning">
        {t("A bill is late since {late_since}.{lenient_until}", {
          late_since: formatDay(m.late_since),
          lenient_until:
            m.lenient_until &&
            " " +
              t("Bookings are allowed until {lenient_until}.", {
                lenient_until: formatDay(m.lenient_until),
              }),
        })}
      </Notice>
    );
  }
  if (m.state === "expired")
    return <Notice tone="warning">{t("It has run out. Renew it to go on.")}</Notice>;
  if (m.state === "suspended") {
    const reason = m.history.find((x) => x.kind === "suspended")?.reason;
    return (
      <Notice tone="warning">
        {t("It is suspended{value}", { value: reason ? `: ${reason}` : "." })}
      </Notice>
    );
  }
  return null;
}

function Bookings({ m }: { m: ClubMembership }) {
  const [past, setPast] = useState(false);
  const bookings = useBookings(
    m.club_id,
    past
      ? { membership_id: m.id, from: m.terms.at(-1)?.starts_on, until: today(), cancelled: true }
      : { membership_id: m.id },
  );
  return (
    <Section
      title={past ? t("Earlier bookings") : t("Bookings")}
      action={
        <Button variant="quiet" onClick={() => setPast(!past)}>
          {past ? t("Show what is to come") : t("Show earlier ones")}
        </Button>
      }
    >
      <Loaded query={bookings}>
        {(rows) => (
          <BookingList
            rows={past ? [...rows].reverse() : rows}
            empty={past ? t("Nothing was booked.") : t("Nothing is booked at the moment.")}
          />
        )}
      </Loaded>
    </Section>
  );
}

function Bills({ m }: { m: ClubMembership }) {
  const bills = useQuery({
    queryKey: ["club-bills", m.club_id, { membership_id: m.id }],
    queryFn: async () =>
      (
        await call(
          api.GET("/clubs/{clubId}/bills", {
            params: { path: { clubId: m.club_id }, query: { membership_id: m.id } },
          }),
        )
      ).data,
    enabled: m.mine || m.can.includes("club.bill.view"),
  });
  if (!m.mine && !m.can.includes("club.bill.view")) return null;
  return (
    <Section title={t("Bills")}>
      <Loaded query={bills}>
        {(rows) => (
          <BillTable rows={rows} currency={m.currency} empty={t("There is no bill yet.")} />
        )}
      </Loaded>
    </Section>
  );
}

export function History({ rows }: { rows: ClubHappening[] }) {
  return (
    <Section title={t("What happened")}>
      <Panel>
        <ol className="divide-y divide-border">
          {rows.map((row, i) => (
            <li key={i} className="px-4 py-3 sm:px-6">
              <p className="font-medium">{happened(row)}</p>
              {row.reason && <p className="break-words">{row.reason}</p>}
              <p className="text-sm text-muted-foreground">
                {formatDateTime(row.at)}
                {row.by && `, ${row.by}`}
              </p>
            </li>
          ))}
        </ol>
      </Panel>
    </Section>
  );
}

const renewForm = z.object({ plan_id: z.string() });

function Renew({
  m,
  onClose,
  onDone,
}: {
  m: ClubMembership;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const plans = usePlans(m.club_id);
  if (!plans.data) return null;
  const offered = plans.data.filter(
    (plan) => plan.status === "active" && (plan.kind !== "corporate" || m.company),
  );
  return (
    <FormDialog
      title={t("Renew the membership")}
      schema={renewForm}
      defaults={{
        plan_id: offered.some((plan) => plan.id === m.plan_id) ? m.plan_id : (offered[0]?.id ?? ""),
      }}
      save={t("Renew")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/club-memberships/{clubMembershipId}/renew", {
            params: { path: { clubMembershipId: m.id } },
            body,
          }),
        );
        await onDone(t("The membership was renewed. The bill is below."));
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="plan_id"
            label={t("Plan")}
            options={offered.map((plan) => [
              plan.id,
              `${plan.name}, ${planPrice(plan, m.currency)}`,
            ])}
          />
          <p className="text-muted-foreground">
            {t("It goes on without a gap after the last day, and a new bill is sent.")}
          </p>
        </>
      )}
    </FormDialog>
  );
}

function ChangePeople({
  m,
  office,
  onClose,
  onDone,
}: {
  m: ClubMembership;
  office: boolean;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const main = m.people.find((person) => person.is_main);
  return (
    <FormDialog
      title={t("Change people")}
      schema={z.object({
        people: z.custom<NewPerson[]>().refine((list) => list.length < m.max_people, {
          message: t("This plan is for at most {value}.", {
            value: count(m.max_people, "person", "people"),
          }),
        }),
      })}
      defaults={{
        people: m.people
          .filter((person) => !person.is_main)
          .map(({ id, name }): NewPerson => ({ id, name })),
      }}
      save={t("Save changes")}
      onClose={onClose}
      onSave={async ({ people }) => {
        await call(
          api.PUT("/club-memberships/{clubMembershipId}/people", {
            params: { path: { clubMembershipId: m.id } },
            body: { people, version: m.version },
          }),
        );
        await onDone(t("The changes were saved."));
      }}
    >
      {(form) => (
        <PeopleFields
          clubId={m.club_id}
          household={!office}
          label={t("Beside {name}", { name: main?.name ?? m.name })}
          value={form.watch("people")}
          error={form.formState.errors.people?.message as string | undefined}
          onChange={(people) =>
            form.setValue("people", people, { shouldValidate: form.formState.isSubmitted })
          }
        />
      )}
    </FormDialog>
  );
}
