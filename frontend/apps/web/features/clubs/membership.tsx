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
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { BillTable } from "./bills";
import { BookingList } from "./booking-list";
import { ShowCard } from "./card";
import { useBookings, useMembership, usePlans } from "./data";
import { InClub, useMayIn } from "./frame";
import { PeopleFields, type NewPerson } from "./people-fields";
import { count, happened, planKinds, planPrice, standing } from "./words";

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
                  title={m.mine ? "Your membership" : m.name}
                  intro={[
                    m.number ? `Member ${m.number}` : "Not a member yet",
                    m.company,
                    m.plan_name,
                  ]
                    .filter(Boolean)
                    .join(", ")}
                  action={
                    <div className="flex flex-wrap gap-3">
                      {m.state === "applied" && main && !office && (
                        <Button onClick={() => show({ name: "withdraw" })}>Take it back</Button>
                      )}
                      {m.state === "applied" && office && (
                        <>
                          <Button onClick={() => show({ name: "decline" })}>Turn down</Button>
                          <Button variant="primary" onClick={() => show({ name: "approve" })}>
                            Accept as a member
                          </Button>
                        </>
                      )}
                      {office && (live || m.state === "suspended") && (
                        <Button onClick={() => show({ name: "end" })}>End it</Button>
                      )}
                      {office && live && (
                        <Button onClick={() => show({ name: "suspend" })}>Suspend</Button>
                      )}
                      {office && m.state === "suspended" && (
                        <Button variant="primary" onClick={() => show({ name: "resume" })}>
                          Make it active again
                        </Button>
                      )}
                      {(office || main) && m.renewable && (
                        <Button variant="primary" onClick={() => show({ name: "renew" })}>
                          Renew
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
                          "Status",
                          <Badge key="s" attention={attention}>
                            {words}
                          </Badge>,
                        ],
                        ["For", planKinds[m.plan_kind]],
                        ...((last ? [["Runs until", formatDay(last.ends_on)]] : []) as [
                          string,
                          string,
                        ][]),
                        ["To pay", formatMoney(m.open_minor, m.currency)],
                      ]}
                    />
                    <State m={m} />
                    {m.blocked && mayHere("club.booking.approve") && (
                      <Button onClick={() => show({ name: "lenient" })}>
                        Let them book anyway
                      </Button>
                    )}
                    {m.note && (
                      <div>
                        <h2 className="text-lg">{m.mine ? "What you wrote" : "What they wrote"}</h2>
                        <Prose>{m.note}</Prose>
                      </div>
                    )}
                  </Panel>
                  <Section
                    title="People"
                    action={
                      (office || main) &&
                      !over &&
                      m.max_people > 1 && (
                        <Button onClick={() => show({ name: "people" })}>Change people</Button>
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
                              {person.you && <span className="text-muted-foreground"> (you)</span>}
                              {person.is_main && m.people.length > 1 && (
                                <span className="text-muted-foreground">
                                  , responsible for the others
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
                                  Card<span className="sr-only"> of {person.name}</span>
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
                    title={`Accept ${m.name} as a member?`}
                    schema={startForm}
                    defaults={{ starts_on: today() }}
                    save="Accept as a member"
                    onClose={close}
                    onSave={async (body) => {
                      await call(
                        api.POST("/club-memberships/{clubMembershipId}/approve", { params, body }),
                      );
                      await finish(`${m.name} is a member now and got the first bill.`);
                    }}
                  >
                    {(form) => <Input form={form} name="starts_on" type="date" label="First day" />}
                  </FormDialog>
                )}
                {open?.name === "decline" && (
                  <ReasonDialog
                    title={`Turn down ${m.name}?`}
                    confirm="Turn down"
                    onClose={close}
                    onSave={async (reason) => {
                      await call(
                        api.POST("/club-memberships/{clubMembershipId}/decline", {
                          params,
                          body: { reason },
                        }),
                      );
                      await finish("The request was turned down.");
                    }}
                  />
                )}
                {open?.name === "withdraw" && (
                  <ActionDialog
                    title="Take back your request?"
                    confirm="Take it back"
                    onClose={close}
                    onSave={async () => {
                      await call(
                        api.POST("/club-memberships/{clubMembershipId}/withdraw", { params }),
                      );
                      await finish("Your request was taken back.");
                    }}
                  >
                    <p>You can ask again later.</p>
                  </ActionDialog>
                )}
                {open?.name === "suspend" && (
                  <ReasonDialog
                    title={`Suspend ${m.name}?`}
                    confirm="Suspend"
                    onClose={close}
                    onSave={async (reason) => {
                      await call(
                        api.POST("/club-memberships/{clubMembershipId}/suspend", {
                          params,
                          body: { reason },
                        }),
                      );
                      await finish("The membership is suspended.");
                    }}
                  >
                    <p>
                      Nobody on this membership can book or get in until you make it active again.
                      Its last day stays the same.
                    </p>
                  </ReasonDialog>
                )}
                {open?.name === "resume" && (
                  <ActionDialog
                    title="Make the membership active again?"
                    confirm="Make it active"
                    tone="primary"
                    onClose={close}
                    onSave={async () => {
                      await call(
                        api.POST("/club-memberships/{clubMembershipId}/resume", { params }),
                      );
                      await finish("The membership is active again.");
                    }}
                  >
                    <p>They can book and get in at once.</p>
                  </ActionDialog>
                )}
                {open?.name === "end" && (
                  <ReasonDialog
                    title={`End the membership of ${m.name}?`}
                    confirm="End membership"
                    onClose={close}
                    onSave={async (reason) => {
                      await call(
                        api.POST("/club-memberships/{clubMembershipId}/end", {
                          params,
                          body: { reason },
                        }),
                      );
                      await finish("The membership has ended.");
                    }}
                  >
                    <p>
                      This cannot be undone. Their bookings are cancelled and taken off the bill.
                      What they paid for the membership itself stays; to give some of it back, take
                      it off its bill.
                    </p>
                  </ReasonDialog>
                )}
                {open?.name === "lenient" && (
                  <FormDialog
                    title={`Let ${m.name} book although a bill is late?`}
                    schema={lenientForm}
                    defaults={{ until: today(), reason: "" }}
                    save="Let them book"
                    onClose={close}
                    onSave={async (body) => {
                      await call(
                        api.POST("/club-memberships/{clubMembershipId}/lenient", { params, body }),
                      );
                      await finish(`They can book until ${formatDay(body.until)}.`);
                    }}
                  >
                    {(form) => (
                      <>
                        <Input form={form} name="until" type="date" label="Until" />
                        <TextArea form={form} name="reason" label="Reason" rows={3} />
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
          ? "The club has your request and will answer."
          : "This request waits for an answer."}
      </p>
    );
  }
  if (m.blocked) {
    return (
      <Notice tone="warning">
        A bill is late since {m.late_since && formatDay(m.late_since)}, so nothing new can be booked
        until it is paid.
      </Notice>
    );
  }
  if (m.late_since) {
    return (
      <Notice tone="warning">
        A bill is late since {formatDay(m.late_since)}.
        {m.lenient_until && ` Bookings are allowed until ${formatDay(m.lenient_until)}.`}
      </Notice>
    );
  }
  if (m.state === "expired")
    return <Notice tone="warning">It has run out. Renew it to go on.</Notice>;
  if (m.state === "suspended") {
    const reason = m.history.find((x) => x.kind === "suspended")?.reason;
    return <Notice tone="warning">It is suspended{reason ? `: ${reason}` : "."}</Notice>;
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
      title={past ? "Earlier bookings" : "Bookings"}
      action={
        <Button variant="quiet" onClick={() => setPast(!past)}>
          {past ? "Show what is to come" : "Show earlier ones"}
        </Button>
      }
    >
      <Loaded query={bookings}>
        {(rows) => (
          <BookingList
            rows={past ? [...rows].reverse() : rows}
            empty={past ? "Nothing was booked." : "Nothing is booked at the moment."}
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
    <Section title="Bills">
      <Loaded query={bills}>
        {(rows) => <BillTable rows={rows} currency={m.currency} empty="There is no bill yet." />}
      </Loaded>
    </Section>
  );
}

export function History({ rows }: { rows: ClubHappening[] }) {
  return (
    <Section title="What happened">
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
      title="Renew the membership"
      schema={renewForm}
      defaults={{
        plan_id: offered.some((plan) => plan.id === m.plan_id) ? m.plan_id : (offered[0]?.id ?? ""),
      }}
      save="Renew"
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/club-memberships/{clubMembershipId}/renew", {
            params: { path: { clubMembershipId: m.id } },
            body,
          }),
        );
        await onDone("The membership was renewed. The bill is below.");
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="plan_id"
            label="Plan"
            options={offered.map((plan) => [
              plan.id,
              `${plan.name}, ${planPrice(plan, m.currency)}`,
            ])}
          />
          <p className="text-muted-foreground">
            It goes on without a gap after the last day, and a new bill is sent.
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
      title="Change people"
      schema={z.object({
        people: z.custom<NewPerson[]>().refine((list) => list.length < m.max_people, {
          message: `This plan is for at most ${count(m.max_people, "person", "people")}.`,
        }),
      })}
      defaults={{
        people: m.people
          .filter((person) => !person.is_main)
          .map(({ id, name }): NewPerson => ({ id, name })),
      }}
      save="Save changes"
      onClose={onClose}
      onSave={async ({ people }) => {
        await call(
          api.PUT("/club-memberships/{clubMembershipId}/people", {
            params: { path: { clubMembershipId: m.id } },
            body: { people, version: m.version },
          }),
        );
        await onDone("The changes were saved.");
      }}
    >
      {(form) => (
        <PeopleFields
          clubId={m.club_id}
          household={!office}
          label={`Beside ${main?.name ?? m.name}`}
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
