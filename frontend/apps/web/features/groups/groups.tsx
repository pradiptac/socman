"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { FormDialog, Input, Select, TextArea, Tick } from "@/components/forms";
import { SearchField } from "@/components/search-field";
import { Badge, Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { useBuildings } from "@/features/property/use-buildings";
import { api, ApiError, call, type UnitPerson } from "@/lib/api/client";
import { optionalText, text, useIdempotencyKey } from "@/lib/forms";
import { count, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useOpenNew } from "@/lib/use-open-new";

export function Groups() {
  const { may, societyId } = useCurrent();
  const [adding, setAdding] = useState(false);
  const openNew = useOpenNew();
  const groups = useQuery({
    queryKey: ["groups", societyId],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/groups", { params: { path: { societyId } } })))
        .data,
  });
  return (
    <>
      <PageHeader
        title={t("Groups")}
        intro={t("A block, a sport or a hobby, with notices and polls of its own.")}
        action={
          groups.data?.can_create &&
          may("society.group.manage") && (
            <Button variant="primary" onClick={() => setAdding(true)}>
              {t("Make a group")}
            </Button>
          )
        }
      />
      <Loaded query={groups}>
        {({ items }) => (
          <Panel>
            {items.length === 0 && (
              <Empty>
                {t("There are no groups yet. The office makes one when residents ask for it.")}
              </Empty>
            )}
            <ul className="divide-y divide-border">
              {items.map((group) => (
                <li key={group.id} className="px-4 py-4 sm:px-6">
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <Link href={`/groups/${group.id}`} className="link text-lg">
                      {group.name}
                    </Link>
                    {group.status === "closed" ? (
                      <Badge>{t("Closed")}</Badge>
                    ) : group.leads ? (
                      <Badge>{t("You look after it")}</Badge>
                    ) : group.member ? (
                      <Badge>{t("You belong to it")}</Badge>
                    ) : (
                      group.asked && <Badge>{t("You asked to join")}</Badge>
                    )}
                  </div>
                  {group.description && (
                    <p className="max-w-prose break-words">{group.description}</p>
                  )}
                  <p className="text-sm text-muted-foreground">
                    {count(group.people, "person", "people")}
                    {group.lead_names.length > 0 &&
                      `. ${t("{names} looks after it", { names: group.lead_names.join(", ") })}`}
                    .
                  </p>
                </li>
              ))}
            </ul>
          </Panel>
        )}
      </Loaded>
      {adding && (
        <NewGroupDialog
          onClose={() => setAdding(false)}
          onDone={(id) => openNew(`/groups/${id}`)}
        />
      )}
    </>
  );
}

/** Finds a resident with a login, for the office. */
export function PersonField({
  value,
  onChange,
  error,
}: {
  value: UnitPerson | null;
  onChange: (person: UnitPerson | null) => void;
  error?: string;
}) {
  const { societyId } = useCurrent();
  return (
    <SearchField
      label={t("Who looks after it")}
      hint={t(
        "A resident with a login. They write to the group, start its polls and decide who joins.",
      )}
      placeholder={t("Name or unit")}
      list={t("People found")}
      another={t("Choose someone else")}
      queryKey={["unit-people", societyId]}
      search={async (q) =>
        (
          await call(
            api.GET("/societies/{societyId}/unit-people", {
              params: { path: { societyId }, query: { q } },
            }),
          )
        ).data.items.map((person) => ({ ...person, id: person.user_id }))
      }
      describe={(person) => [person.name, person.units]}
      error={error}
      value={value && { ...value, id: value.user_id }}
      onChange={onChange}
    />
  );
}

const newGroup = z.object({
  name: text(100),
  description: optionalText(1000),
  building_id: z.string().transform((value) => value || null),
  asks_first: z.boolean(),
});

function NewGroupDialog({
  onClose,
  onDone,
}: {
  onClose: () => void;
  onDone: (id: string) => void;
}) {
  const { societyId } = useCurrent();
  const buildings = useBuildings();
  const keyOf = useIdempotencyKey();
  const [lead, setLead] = useState<UnitPerson | null>(null);
  const [missing, setMissing] = useState(false);
  return (
    <FormDialog
      title={t("Make a group")}
      schema={newGroup}
      defaults={{ name: "", description: "", building_id: "", asks_first: false }}
      save={t("Make the group")}
      onClose={onClose}
      onSave={async (values) => {
        setMissing(!lead);
        if (!lead) throw new ApiError(0, "LEAD", t("Choose who looks after the group."));
        const body = { ...values, lead_id: lead.user_id };
        const { data } = await call(
          api.POST("/societies/{societyId}/groups", {
            params: { path: { societyId }, header: { "Idempotency-Key": keyOf(body) } },
            body,
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <Input
            form={form}
            name="name"
            label={t("Name")}
            hint={t("Such as Tower A or Badminton.")}
          />
          <TextArea
            form={form}
            name="description"
            label={t("What it is for (optional)")}
            rows={2}
          />
          <Select
            form={form}
            name="building_id"
            label={t("Who belongs to it")}
            empty={t("Whoever joins")}
            options={(buildings.data ?? []).map((building) => [
              building.id,
              t("Everyone of {name}", { name: building.name }),
            ])}
          />
          {!form.watch("building_id") && (
            <Tick
              form={form}
              name="asks_first"
              label={t("Whoever looks after it decides who may join")}
            />
          )}
          <PersonField
            value={lead}
            onChange={setLead}
            error={missing && !lead ? t("Choose someone.") : undefined}
          />
        </>
      )}
    </FormDialog>
  );
}
