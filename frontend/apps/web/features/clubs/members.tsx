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
import { t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";

import { usePlans } from "./data";
import { InClub, useMayIn } from "./frame";
import { PeopleFields, type NewPerson } from "./people-fields";
import { planPrice, standing } from "./words";

const filters = () =>
  [
    ["", t("All")],
    ["applied", t("Waiting for an answer")],
    ["current", t("Active")],
    ["late", t("With a late bill")],
    ["expired", t("Expired")],
    ["not_started", t("Starting later")],
    ["suspended", t("Suspended")],
    ["over", t("Ended or turned down")],
  ] as const;

export function Members({ id }: { id: string }) {
  return <InClub id={id}>{(club) => <MemberList club={club} />}</InClub>;
}

function MemberList({ club }: { club: Club }) {
  const mayIn = useMayIn(club);
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  const [typed, setTyped] = useState("");
  const [state, setState] = useState<ReturnType<typeof filters>[number][0]>("");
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
        title={t("Members")}
        action={
          mayIn("club.membership.manage") &&
          club.status === "active" && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              {t("Add a member")}
            </Button>
          )
        }
      />
      <div className="mb-4 flex flex-wrap gap-3">
        <input
          type="search"
          aria-label={t("Search members")}
          placeholder={t("Name, company or number")}
          className="control max-w-sm"
          value={typed}
          onChange={(event) => setTyped(event.target.value)}
        />
        <select
          aria-label={t("Which members")}
          className="control max-w-60"
          value={state}
          onChange={(event) => setState(event.target.value as typeof state)}
        >
          {filters().map(([value, words]) => (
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
              <Empty>
                {state || search ? t("Nobody matches.") : t("There are no members yet.")}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Name")}</th>
                    <th scope="col">{t("Plan")}</th>
                    <th scope="col">{t("Status")}</th>
                    <th scope="col">{t("Runs until")}</th>
                    <th scope="col" className="amount">
                      {t("To pay")}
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
                              row.number && t("Member {number}", { number: row.number }),
                              row.company,
                              row.people > 1 && t("{people} people", { people: row.people }),
                            ]
                              .filter(Boolean)
                              .join(", ")}
                          </span>
                        </td>
                        <td data-label={t("Plan")}>{row.plan_name}</td>
                        <td data-label={t("Status")}>
                          <Badge attention={attention}>{words}</Badge>
                        </td>
                        <td data-label={t("Runs until")}>
                          {row.last_day ? formatDay(row.last_day) : t("Not started")}
                        </td>
                        <td data-label={t("To pay")} className="amount">
                          {formatMoney(row.open_minor, club.currency)}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            )}
            <LoadMore query={members} words={t("Show older memberships")} />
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
      plan_id: chosen(t("Choose a plan.")),
      people: z.custom<NewPerson[]>().refine((list) => list.length > 0, {
        message: t("Choose who becomes a member."),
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
          message: t("This plan is for at most {max_people}.", { max_people: plan.max_people }),
        });
      }
      if (plan.kind === "corporate" && !values.company) {
        ctx.addIssue({
          code: "custom",
          path: ["company"],
          message: t("Enter the name of the company."),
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
      title={t("Add a member")}
      schema={memberForm(offered)}
      defaults={{
        plan_id: offered.length === 1 ? offered[0]!.id : "",
        people: [],
        company: "",
        starts_on: today(),
      }}
      save={t("Add member")}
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
            label={t("Plan")}
            empty={t("Choose one")}
            options={offered.map((plan) => [
              plan.id,
              `${plan.name}, ${planPrice(plan, club.currency)}`,
            ])}
          />
          {offered.find((plan) => plan.id === form.watch("plan_id"))?.kind === "corporate" && (
            <Input form={form} name="company" label={t("Name of the company")} />
          )}
          <PeopleFields
            clubId={club.id}
            label={t("Who becomes a member. The first answers for the others.")}
            value={form.watch("people")}
            error={form.formState.errors.people?.message as string | undefined}
            onChange={(people) =>
              form.setValue("people", people, { shouldValidate: form.formState.isSubmitted })
            }
          />
          <Input form={form} name="starts_on" type="date" label={t("First day")} />
          <p className="text-sm text-muted-foreground">{t("The first bill is sent at once.")}</p>
        </>
      )}
    </FormDialog>
  );
}
