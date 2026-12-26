"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Badge, Button, Empty, Loaded, PageHeader, Panel, Prose, Section } from "@/components/ui";
import { PersonField, type Person } from "@/features/residents/person-search";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type Committee, type Term } from "@/lib/api/client";
import { chosen, day, optionalDay, optionalText, text } from "@/lib/forms";
import { formatPeriod, phase, today } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { positions } from "./words";

export function useCommittees(enabled = true) {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["committees", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/committees", { params: { path: { societyId } } }),
        )
      ).data,
    enabled,
  });
}

const details = { name: text(120), purpose: optionalText(500) };

export function Committees() {
  const { me, may, societyId } = useCurrent();
  const openNew = useOpenNew();
  const committees = useCommittees();
  const [adding, setAdding] = useState(false);
  const mayManage = may("society.committee.manage");
  return (
    <>
      <PageHeader
        title={t("Committees")}
        intro={t("Who runs {society_name}, today and in earlier terms.", {
          society_name: me.context.society_name,
        })}
        action={
          mayManage && (
            <Button variant="primary" onClick={() => setAdding(true)}>
              <Plus aria-hidden />
              {t("Add committee")}
            </Button>
          )
        }
      />
      <Loaded query={committees}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("There are no committees yet.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Committee")}</th>
                    <th scope="col">{t("Members today")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((committee) => (
                    <tr key={committee.id}>
                      <td>
                        <Link href={`/committees/${committee.id}`} className="link">
                          {committee.name}
                        </Link>{" "}
                        {committee.status === "dissolved" && <Badge>{t("Dissolved")}</Badge>}
                        {committee.purpose && (
                          <p className="text-sm text-muted-foreground">{committee.purpose}</p>
                        )}
                      </td>
                      <td data-label={t("Members today")}>{committee.member_count}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Panel>
        )}
      </Loaded>
      {adding && (
        <FormDialog
          title={t("Add committee")}
          schema={z.object(details)}
          defaults={{ name: "", purpose: "" }}
          save={t("Add committee")}
          onClose={() => setAdding(false)}
          onSave={async (body) => {
            const { data } = await call(
              api.POST("/societies/{societyId}/committees", {
                params: { path: { societyId } },
                body,
              }),
            );
            openNew(`/committees/${data.id}`);
          }}
        >
          {(form) => (
            <>
              <Input
                form={form}
                name="name"
                label={t("Name")}
                hint={t("Such as Managing committee.")}
              />
              <TextArea form={form} name="purpose" label={t("Purpose (optional)")} rows={3} />
            </>
          )}
        </FormDialog>
      )}
    </>
  );
}

export function CommitteeDetails({ id }: { id: string }) {
  const { may, can } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<
    { name: "edit"; committee: Committee } | { name: "add" } | { name: "end"; term: Term }
  >();
  const query = useQuery({
    queryKey: ["committee", id],
    queryFn: async () =>
      (await call(api.GET("/committees/{committeeId}", { params: { path: { committeeId: id } } })))
        .data,
  });
  // Terms name people from the register, so whoever adds one must be able to search it.
  const mayAdd = may("society.committee.manage") && can("resident.profile.view");
  const table = (terms: Term[], mayEnd: boolean) => (
    <table className="table">
      <thead>
        <tr>
          <th scope="col">{t("Name")}</th>
          <th scope="col">{t("Position")}</th>
          <th scope="col">{t("Term")}</th>
          {mayEnd && (
            <th scope="col">
              <span className="sr-only">{t("Actions")}</span>
            </th>
          )}
        </tr>
      </thead>
      <tbody>
        {terms.map((term) => (
          <tr key={term.id}>
            <td className="font-semibold">{term.display_name}</td>
            <td data-label={t("Position")}>{positions[term.position]}</td>
            <td data-label={t("Term")}>
              {formatPeriod(term)}
              {phase(term) === "upcoming" && " (not started)"}
            </td>
            {mayEnd && (
              <td className="sm:text-right">
                <Button variant="quiet" onClick={() => show({ name: "end", term })}>
                  {t("End term")}
                  <span className="sr-only">
                    {" "}
                    {t("of {display_name}", { display_name: term.display_name })}
                  </span>
                </Button>
              </td>
            )}
          </tr>
        ))}
      </tbody>
    </table>
  );
  return (
    <Loaded query={query}>
      {(committee) => {
        const active = committee.status === "active";
        const live = committee.terms.filter((term) => phase(term) !== "past");
        const past = committee.terms.filter((term) => phase(term) === "past");
        const mayManage = may("society.committee.manage");
        return (
          <>
            <PageHeader
              title={committee.name}
              action={
                <div className="flex flex-wrap items-center gap-3">
                  {!active && <Badge>{t("Dissolved")}</Badge>}
                  {mayManage && active && (
                    <Button onClick={() => show({ name: "edit", committee })}>{t("Edit")}</Button>
                  )}
                  {mayAdd && active && (
                    <Button variant="primary" onClick={() => show({ name: "add" })}>
                      <Plus aria-hidden />
                      {t("Add member")}
                    </Button>
                  )}
                </div>
              }
            />
            <Done message={done} />
            <div className="space-y-10">
              {committee.purpose && <Prose>{committee.purpose}</Prose>}
              <Section title={t("Members")}>
                <Panel>
                  {live.length === 0 ? (
                    <Empty>{t("Nobody serves on this committee today.")}</Empty>
                  ) : (
                    table(live, mayManage && active)
                  )}
                </Panel>
              </Section>
              {past.length > 0 && (
                <Section title={t("Earlier terms")}>
                  <Panel>{table(past, false)}</Panel>
                </Section>
              )}
            </div>
            {open?.name === "edit" && (
              <FormDialog
                title={t("Edit {name}", { name: open.committee.name })}
                schema={z.object({ ...details, status: z.enum(["active", "dissolved"]) })}
                defaults={{
                  name: open.committee.name,
                  purpose: open.committee.purpose ?? "",
                  status: open.committee.status,
                }}
                save={t("Save changes")}
                onClose={close}
                onSave={async (values) => {
                  await call(
                    api.PATCH("/committees/{committeeId}", {
                      params: { path: { committeeId: id } },
                      body: { ...values, version: open.committee.version },
                    }),
                  );
                  await finish(t("Changes saved."));
                }}
              >
                {(form) => (
                  <>
                    <Input form={form} name="name" label={t("Name")} />
                    <TextArea form={form} name="purpose" label={t("Purpose (optional)")} rows={3} />
                    <Select
                      form={form}
                      name="status"
                      label={t("Status")}
                      hint={t(
                        "Dissolving it ends every term today and cannot be undone. The history stays.",
                      )}
                      options={[
                        ["active", t("Active")],
                        ["dissolved", t("Dissolved")],
                      ]}
                    />
                  </>
                )}
              </FormDialog>
            )}
            {open?.name === "add" && <AddMember id={id} onClose={close} onDone={finish} />}
            {open?.name === "end" && (
              <FormDialog
                title={t("End the term of {display_name}", {
                  display_name: open.term.display_name,
                })}
                schema={z.object({ valid_until: day })}
                defaults={{ valid_until: today() }}
                save={t("End term")}
                tone="danger"
                onClose={close}
                onSave={async (body) => {
                  await call(
                    api.POST("/committee-members/{committeeMemberId}/end", {
                      params: { path: { committeeMemberId: open.term.id } },
                      body,
                    }),
                  );
                  await finish(
                    t("The term of {display_name} has an end date.", {
                      display_name: open.term.display_name,
                    }),
                  );
                }}
              >
                {(form) => (
                  <Input
                    form={form}
                    name="valid_until"
                    type="date"
                    label={t("No longer in office from")}
                    hint={t(
                      "Roles in CommunityOS are separate. Take them away under Roles when they are no longer needed.",
                    )}
                  />
                )}
              </FormDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}

const newTerm = z.object({
  resident_id: chosen(say("Choose a person.")),
  position: z.enum(codesOf(positions)),
  valid_from: day,
  valid_until: optionalDay,
});

function AddMember({
  id,
  onClose,
  onDone,
}: {
  id: string;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const [person, setPerson] = useState<Person | null>(null);
  return (
    <FormDialog
      title={t("Add a committee member")}
      schema={newTerm}
      defaults={{ resident_id: "", position: "member", valid_from: "", valid_until: "" }}
      save={t("Add member")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/committees/{committeeId}/members", {
            params: { path: { committeeId: id } },
            body,
          }),
        );
        await onDone(
          t("{name} was added as {value}.", {
            name: person?.name,
            value: positions[body.position].toLowerCase(),
          }),
        );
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
          <Select form={form} name="position" label={t("Position")} options={choices(positions)} />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input form={form} name="valid_from" type="date" label={t("In office from")} />
            <Input
              form={form}
              name="valid_until"
              type="date"
              label={t("End of the term (optional)")}
            />
          </div>
        </>
      )}
    </FormDialog>
  );
}
