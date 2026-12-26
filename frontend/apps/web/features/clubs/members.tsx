"use client";

import { Plus } from "lucide-react";
import Link from "next/link";
import { useDeferredValue, useState } from "react";
import { z } from "zod";

import { FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call, type Club, type ClubPlan } from "@/lib/api/client";
import { chosen, optionalDay, optionalText } from "@/lib/forms";
import { formatDay, formatMoney, today } from "@/lib/format";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";

import { usePlans } from "./data";
import { InClub, useMayIn } from "./frame";
import { PeopleFields, type NewPerson } from "./people-fields";
import { planPrice, standing } from "./words";

const filters = [
  ["", "All"],
  ["applied", "Waiting for an answer"],
  ["current", "Active"],
  ["late", "With a late bill"],
  ["expired", "Expired"],
  ["not_started", "Starting later"],
  ["suspended", "Suspended"],
  ["over", "Ended or turned down"],
] as const;

export function Members({ id }: { id: string }) {
  return <InClub id={id}>{(club) => <MemberList club={club} />}</InClub>;
}

function MemberList({ club }: { club: Club }) {
  const mayIn = useMayIn(club);
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  const [typed, setTyped] = useState("");
  const [state, setState] = useState<(typeof filters)[number][0]>("");
  const search = useDeferredValue(typed.trim());
  const members = usePages(["club-memberships", club.id, state, search], (cursor) =>
    call(
      api.GET("/clubs/{clubId}/memberships", {
        params: {
          path: { clubId: club.id },
          query: { cursor, state: state || undefined, search: search || undefined },
        },
      }),
    ),
  );
  return (
    <>
      <PageHeader
        title="Members"
        action={
          mayIn("club.membership.manage") &&
          club.status === "active" && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              Add a member
            </Button>
          )
        }
      />
      <div className="mb-4 flex flex-wrap gap-3">
        <input
          type="search"
          aria-label="Search members"
          placeholder="Name, company or number"
          className="control max-w-sm"
          value={typed}
          onChange={(event) => setTyped(event.target.value)}
        />
        <select
          aria-label="Which members"
          className="control max-w-60"
          value={state}
          onChange={(event) => setState(event.target.value as typeof state)}
        >
          {filters.map(([value, words]) => (
            <option key={value} value={value}>
              {words}
            </option>
          ))}
        </select>
      </div>
      <Loaded query={members}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{state || search ? "Nobody matches." : "There are no members yet."}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Name</th>
                    <th scope="col">Plan</th>
                    <th scope="col">Status</th>
                    <th scope="col">Runs until</th>
                    <th scope="col" className="amount">
                      To pay
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => {
                    const [words, attention] = standing(row);
                    return (
                      <tr key={row.id}>
                        <td>
                          <Link href={`/club-memberships/${row.id}`} className="link">
                            {row.name}
                          </Link>
                          <span className="block text-sm text-muted-foreground">
                            {[
                              row.number && `Member ${row.number}`,
                              row.company,
                              row.people > 1 && `${row.people} people`,
                            ]
                              .filter(Boolean)
                              .join(", ")}
                          </span>
                        </td>
                        <td data-label="Plan">{row.plan_name}</td>
                        <td data-label="Status">
                          <Badge attention={attention}>{words}</Badge>
                        </td>
                        <td data-label="Runs until">
                          {row.last_day ? formatDay(row.last_day) : "Not started"}
                        </td>
                        <td data-label="To pay" className="amount">
                          {formatMoney(row.open_minor, club.currency)}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            )}
            <LoadMore query={members} words="Show older memberships" />
          </Panel>
        )}
      </Loaded>
      {open && (
        <AddMember
          club={club}
          onClose={close}
          onDone={(membershipId) => openNew(`/club-memberships/${membershipId}`)}
        />
      )}
    </>
  );
}

const memberForm = (plans: ClubPlan[]) =>
  z
    .object({
      plan_id: chosen("Choose a plan."),
      people: z.custom<NewPerson[]>().refine((list) => list.length > 0, {
        message: "Choose who becomes a member.",
      }),
      company: optionalText(120),
      starts_on: optionalDay,
    })
    .superRefine((values, ctx) => {
      const plan = plans.find((p) => p.id === values.plan_id);
      if (!plan) return;
      if (values.people.length > plan.max_people) {
        ctx.addIssue({
          code: "custom",
          path: ["people"],
          message: `This plan is for at most ${plan.max_people}.`,
        });
      }
      if (plan.kind === "corporate" && !values.company) {
        ctx.addIssue({
          code: "custom",
          path: ["company"],
          message: "Enter the name of the company.",
        });
      }
    });

function AddMember({
  club,
  onClose,
  onDone,
}: {
  club: Club;
  onClose: () => void;
  onDone: (id: string) => void;
}) {
  const plans = usePlans(club.id);
  if (!plans.data) return null;
  const offered = plans.data.filter((plan) => plan.status === "active");
  return (
    <FormDialog
      title="Add a member"
      schema={memberForm(offered)}
      defaults={{
        plan_id: offered.length === 1 ? offered[0]!.id : "",
        people: [],
        company: "",
        starts_on: today(),
      }}
      save="Add member"
      onClose={onClose}
      onSave={async (body, key) => {
        const { data } = await call(
          api.POST("/clubs/{clubId}/memberships", {
            params: { path: { clubId: club.id }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="plan_id"
            label="Plan"
            empty="Choose one"
            options={offered.map((plan) => [
              plan.id,
              `${plan.name}, ${planPrice(plan, club.currency)}`,
            ])}
          />
          {offered.find((plan) => plan.id === form.watch("plan_id"))?.kind === "corporate" && (
            <Input form={form} name="company" label="Name of the company" />
          )}
          <PeopleFields
            clubId={club.id}
            label="Who becomes a member. The first answers for the others."
            value={form.watch("people")}
            error={form.formState.errors.people?.message as string | undefined}
            onChange={(people) =>
              form.setValue("people", people, { shouldValidate: form.formState.isSubmitted })
            }
          />
          <Input form={form} name="starts_on" type="date" label="First day" />
          <p className="text-sm text-muted-foreground">The first bill is sent at once.</p>
        </>
      )}
    </FormDialog>
  );
}
