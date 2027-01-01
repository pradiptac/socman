"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Loaded, Panel, Section } from "@/components/ui";
import { AskDialog } from "@/features/household/ask-dialog";
import { PeopleField, PersonField, type Person } from "@/features/residents/person-search";
import { relationTo, useMyRecord } from "@/features/residents/use-my-record";
import { api, call, type HouseholdMember, type Occupancy, type Unit } from "@/lib/api/client";
import { chosen, day, optionalDay } from "@/lib/forms";
import { formatPeriod, phase, today } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { StillOpen } from "./leaving";
import { choices, codesOf, relationships, uses } from "./words";

type Open =
  | { name: "in" | "ask" }
  | { name: "out" | "join"; occupancy: Occupancy }
  | { name: "leave"; member: HouseholdMember };

export function Occupants({ unit }: { unit: Unit }) {
  const { may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const all = useQuery({
    queryKey: ["occupancies", unit.id],
    queryFn: async () =>
      (
        await call(
          api.GET("/units/{unitId}/occupancies", { params: { path: { unitId: unit.id } } }),
        )
      ).data,
    enabled: unit.history_visible,
  });
  const query = unit.history_visible
    ? all
    : { ...all, data: unit.occupancy ? [unit.occupancy] : [], error: null };
  const mayManage = may("property.unit.manage");
  const relation = relationTo(useMyRecord().data, unit.id);
  const mayAsk =
    !mayManage &&
    may("property.move_request.create") &&
    unit.status === "active" &&
    (relation.owns || relation.livesHere);
  return (
    <Section
      title={t("Occupants")}
      action={
        <>
          {mayManage && unit.status === "active" && (
            <Button onClick={() => show({ name: "in" })}>{t("Record a move-in")}</Button>
          )}
          {mayAsk && (
            <Button onClick={() => show({ name: "ask" })}>
              {t("Tell the office about a change")}
            </Button>
          )}
        </>
      }
    >
      <Done message={done} />
      <Loaded query={query}>
        {(rows) => {
          const live = rows.filter((o) => phase(o) !== "past");
          const earlier = rows.filter((o) => phase(o) === "past");
          return (
            <>
              {live.every((o) => phase(o) === "upcoming") && (
                <Panel>
                  <Empty>{t("The unit is vacant.")}</Empty>
                </Panel>
              )}
              {live.map((occupancy) => (
                <Household
                  key={occupancy.id}
                  occupancy={occupancy}
                  onOut={mayManage && (() => show({ name: "out", occupancy }))}
                  onJoin={mayManage && (() => show({ name: "join", occupancy }))}
                  onLeave={mayManage && ((member) => show({ name: "leave", member }))}
                />
              ))}
              {earlier.length > 0 && (
                <details className="mt-3">
                  <summary className="cursor-pointer py-2 font-medium text-primary">
                    {t("Earlier occupants ({count})", { count: earlier.length })}
                  </summary>
                  <div className="space-y-3">
                    {earlier.map((occupancy) => (
                      <Household key={occupancy.id} occupancy={occupancy} />
                    ))}
                  </div>
                </details>
              )}
            </>
          );
        }}
      </Loaded>

      {open?.name === "ask" && <AskDialog unit={unit} {...relation} onClose={close} />}
      {open?.name === "in" && <MoveIn unit={unit} onClose={close} onDone={finish} />}
      {open?.name === "out" && (
        <FormDialog
          title={t("Record the move out of {code}", { code: unit.code })}
          schema={endForm}
          defaults={{ valid_until: today() }}
          save={t("Record move-out")}
          tone="danger"
          onClose={close}
          onSave={async (body) => {
            await call(
              api.POST("/occupancies/{occupancyId}/end", {
                params: { path: { occupancyId: open.occupancy.id } },
                body,
              }),
            );
            await finish(t("The move-out was recorded."));
          }}
        >
          {(form) => (
            <>
              <StillOpen unitId={unit.id} />
              <Input
                form={form}
                name="valid_until"
                type="date"
                label={t("Day of the move")}
                hint={t(
                  "The whole household loses access on this day. It cannot be postponed later.",
                )}
              />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "join" && <Join occupancy={open.occupancy} onClose={close} onDone={finish} />}
      {open?.name === "leave" && (
        <FormDialog
          title={t("{display_name} leaves the household", {
            display_name: open.member.display_name,
          })}
          schema={endForm}
          defaults={{ valid_until: today() }}
          save={t("Record departure")}
          tone="danger"
          onClose={close}
          onSave={async (body) => {
            await call(
              api.POST("/household-members/{householdMemberId}/end", {
                params: { path: { householdMemberId: open.member.id } },
                body,
              }),
            );
            await finish(
              t("The departure of {display_name} was recorded.", {
                display_name: open.member.display_name,
              }),
            );
          }}
        >
          {(form) => (
            <Input
              form={form}
              name="valid_until"
              type="date"
              label={t("Day of departure")}
              hint={t("They lose access on this day. The others stay.")}
            />
          )}
        </FormDialog>
      )}
    </Section>
  );
}

function Household({
  occupancy,
  onOut,
  onJoin,
  onLeave,
}: {
  occupancy: Occupancy;
  onOut?: false | (() => void);
  onJoin?: false | (() => void);
  onLeave?: false | ((member: HouseholdMember) => void);
}) {
  const { can } = useCurrent();
  return (
    <Panel className="mb-3">
      <div className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-3">
        <p>
          <span className="font-semibold">{uses[occupancy.occupancy_type]}</span>{" "}
          <span className="text-muted-foreground">
            {formatPeriod(occupancy)}
            {phase(occupancy) === "upcoming" && ` (${t("not started")})`}
          </span>
        </p>
        <div className="flex flex-wrap gap-x-4">
          {onJoin && (
            <Button variant="quiet" onClick={onJoin}>
              {t("Add someone")}
            </Button>
          )}
          {onOut && (
            <Button variant="quiet" onClick={onOut}>
              {t("Record a move-out")}
            </Button>
          )}
        </div>
      </div>
      {occupancy.members && occupancy.members.length > 0 && (
        <table className="table">
          <thead className="sr-only">
            <tr>
              <th scope="col">{t("Name")}</th>
              <th scope="col">{t("Relationship")}</th>
              <th scope="col">{t("Period")}</th>
              <th scope="col">{t("Actions")}</th>
            </tr>
          </thead>
          <tbody>
            {occupancy.members.map((member) => (
              <tr key={member.id}>
                <td>
                  {can("resident.profile.view") ? (
                    <Link href={`/residents/${member.resident_id}`} className="link">
                      {member.display_name}
                    </Link>
                  ) : (
                    <span className="font-semibold">{member.display_name}</span>
                  )}
                </td>
                <td>
                  {member.relationship === "primary" ? (
                    <Badge>{relationships.primary}</Badge>
                  ) : (
                    relationships[member.relationship]
                  )}
                </td>
                <td className="text-muted-foreground">
                  {member.valid_from === occupancy.valid_from &&
                  member.valid_until === occupancy.valid_until
                    ? t("The whole time")
                    : formatPeriod(member)}
                </td>
                <td className="sm:text-right">
                  {onLeave && phase(member) !== "past" && (
                    <Button variant="quiet" onClick={() => onLeave(member)}>
                      {t("Leaves")}
                      <span className="sr-only">
                        {" "}
                        {t("the household: {display_name}", { display_name: member.display_name })}
                      </span>
                    </Button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Panel>
  );
}

const endForm = z.object({ valid_until: day });
const occupiedUses = {
  owner_occupied: uses.owner_occupied,
  rented: uses.rented,
  commercial: uses.commercial,
};
const relation = z.enum(codesOf(relationships));
type Saved = { onClose: () => void; onDone: (message: string) => Promise<unknown> };

const moveIn = z.object({
  occupancy_type: z.enum(codesOf(occupiedUses)),
  valid_from: day,
  valid_until: optionalDay,
  members: z
    .array(z.object({ resident_id: z.string(), name: z.string(), relationship: relation }))
    .refine((list) => list.filter((m) => m.relationship === "primary").length === 1, {
      error: () => t("Choose who moves in, and make exactly one of them the main contact."),
    }),
});

function MoveIn({ unit, onClose, onDone }: { unit: Unit } & Saved) {
  return (
    <FormDialog
      title={t("Record a move into {code}", { code: unit.code })}
      schema={moveIn}
      defaults={{ occupancy_type: "owner_occupied", valid_from: "", valid_until: "", members: [] }}
      save={t("Record move-in")}
      onClose={onClose}
      onSave={async ({ members, ...body }) => {
        await call(
          api.POST("/units/{unitId}/occupancies", {
            params: { path: { unitId: unit.id } },
            body: {
              ...body,
              members: members.map(({ resident_id, relationship }) => ({
                resident_id,
                relationship,
              })),
            },
          }),
        );
        await onDone(t("The move-in was recorded."));
      }}
    >
      {(form) => {
        const members = form.watch("members");
        const set = (next: typeof members) =>
          form.setValue("members", next, { shouldValidate: form.formState.isSubmitted });
        const { errors } = form.formState;
        return (
          <>
            <Select
              form={form}
              name="occupancy_type"
              label={t("Use")}
              options={choices(occupiedUses)}
            />
            <div className="grid gap-4 sm:grid-cols-2">
              <Input form={form} name="valid_from" type="date" label={t("Day of the move")} />
              <Input
                form={form}
                name="valid_until"
                type="date"
                label={t("Agreed end (optional)")}
                hint={t("Such as the end of the lease.")}
              />
            </div>
            <PeopleField
              label={t("Who moves in")}
              error={errors.members?.message ?? errors.members?.root?.message}
              people={members.map((m) => ({ id: m.resident_id, name: m.name }))}
              onAdd={(person) =>
                set([
                  ...members,
                  {
                    resident_id: person.id,
                    name: person.name,
                    relationship: members.length ? "relative" : "primary",
                  },
                ])
              }
              onRemove={(index) => set(members.filter((_, i) => i !== index))}
            >
              {(index, person) => (
                <Select
                  form={form}
                  name={`members.${index}.relationship`}
                  label={t("Relationship of {name}", { name: person.name })}
                  options={choices(relationships)}
                />
              )}
            </PeopleField>
          </>
        );
      }}
    </FormDialog>
  );
}

const joining = z.object({
  resident_id: chosen(say("Choose a person.")),
  relationship: relation,
  valid_from: day,
  valid_until: optionalDay,
});

function Join({ occupancy, onClose, onDone }: { occupancy: Occupancy } & Saved) {
  const [person, setPerson] = useState<Person | null>(null);
  return (
    <FormDialog
      title={t("Add someone to the household")}
      schema={joining}
      defaults={{ resident_id: "", relationship: "relative", valid_from: "", valid_until: "" }}
      save={t("Add to household")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/occupancies/{occupancyId}/members", {
            params: { path: { occupancyId: occupancy.id } },
            body,
          }),
        );
        await onDone(t("{name} was added to the household.", { name: person?.name }));
      }}
    >
      {(form) => (
        <>
          <PersonField
            label={t("Person")}
            error={form.formState.errors.resident_id?.message}
            value={person}
            onChange={(next) => {
              setPerson(next);
              form.setValue("resident_id", next?.id ?? "", {
                shouldValidate: form.formState.isSubmitted,
              });
            }}
          />
          <Select
            form={form}
            name="relationship"
            label={t("Relationship to the main contact")}
            options={choices(relationships)}
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input form={form} name="valid_from" type="date" label={t("Lives here from")} />
            <Input form={form} name="valid_until" type="date" label={t("Until (optional)")} />
          </div>
        </>
      )}
    </FormDialog>
  );
}
