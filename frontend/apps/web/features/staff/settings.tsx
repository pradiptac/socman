"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { api, call, type LeaveType, type Workplace } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { useWorkplaces } from "./data";
import { InWorkplace } from "./frame";
import { dayCount } from "./words";

export function StaffSettings() {
  return (
    <InWorkplace title={t("Staff settings")}>
      {(place) => (
        <>
          <PageHeader
            title={t("Staff settings")}
            intro={t("The kinds of leave at {name}, and how many days everyone has in a year.", {
              name: place.name,
            })}
          />
          <LeaveTypes place={place} />
        </>
      )}
    </InWorkplace>
  );
}

function LeaveTypes({ place }: { place: Workplace }) {
  const { societyId } = useCurrent();
  const { may } = useWorkplaces();
  const manages = may("employee.manage");
  const { open, done, show, close, finish } = useDialogs<
    { name: "add" } | { name: "edit"; type: LeaveType }
  >();
  const types = useQuery({
    queryKey: ["leave-types", societyId, place.club_id],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/leave-types", {
            params: { path: { societyId }, query: { club_id: place.club_id ?? undefined } },
          }),
        )
      ).data,
  });
  return (
    <>
      <Done message={done} />
      <Section
        title={t("Kinds of leave")}
        action={
          manages && (
            <Button onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              {t("Add a kind")}
            </Button>
          )
        }
      >
        <Loaded query={types}>
          {(rows) => (
            <Panel>
              {rows.length === 0 ? (
                <Empty>{t("None yet. Without any, nobody can ask for leave.")}</Empty>
              ) : (
                <ul className="divide-y divide-border">
                  {rows.map((type) => (
                    <li
                      key={type.id}
                      className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-3"
                    >
                      <div>
                        <p className="font-medium">
                          {type.name}{" "}
                          {type.status === "closed" && <Badge>{t("No longer offered")}</Badge>}
                        </p>
                        <p className="text-sm text-muted-foreground">
                          {type.days_per_year === null
                            ? t("No limit")
                            : t("{value} a year", { value: dayCount(type.days_per_year) })}
                          , {type.paid ? "paid" : t("not paid")}
                        </p>
                      </div>
                      {manages && (
                        <Button variant="quiet" onClick={() => show({ name: "edit", type })}>
                          {t("Change")}
                          <span className="sr-only"> {type.name}</span>
                        </Button>
                      )}
                    </li>
                  ))}
                </ul>
              )}
            </Panel>
          )}
        </Loaded>
        <p className="mt-2 max-w-prose text-sm text-muted-foreground">
          {t(
            "Laws may ask for a minimum. Check the numbers with someone who knows the rules where you are.",
          )}
        </p>
      </Section>
      {open && (
        <TypeForm
          place={place}
          type={open.name === "edit" ? open.type : undefined}
          onClose={close}
          onDone={finish}
        />
      )}
    </>
  );
}

const perYear = z
  .string()
  .trim()
  .regex(/^(\d{1,3}(\.5)?)?$/, say("Enter days, such as 12 or 7.5."))
  .transform((value) => (value ? Number(value) : null));

function TypeForm({
  place,
  type,
  onClose,
  onDone,
}: {
  place: Workplace;
  type?: LeaveType;
  onClose: () => void;
  onDone: (message: string) => unknown;
}) {
  const { societyId } = useCurrent();
  return (
    <FormDialog
      title={type ? t("Change “{name}”", { name: type.name }) : t("Add a kind of leave")}
      schema={z.object({
        name: text(60),
        days_per_year: perYear,
        paid: z.enum(["yes", "no"]).transform((value) => value === "yes"),
        status: z.enum(["active", "closed"]),
      })}
      defaults={{
        name: type?.name ?? "",
        days_per_year: type?.days_per_year?.toString() ?? "",
        paid: type?.paid === false ? "no" : "yes",
        status: type?.status ?? "active",
      }}
      save={t("Save")}
      onClose={onClose}
      onSave={async ({ status, ...body }) => {
        if (type) {
          await call(
            api.PATCH("/leave-types/{leaveTypeId}", {
              params: { path: { leaveTypeId: type.id } },
              body: { ...body, status, version: type.version },
            }),
          );
        } else {
          await call(
            api.POST("/societies/{societyId}/leave-types", {
              params: { path: { societyId } },
              body: { ...body, club_id: place.club_id },
            }),
          );
        }
        await onDone(t("“{name}” was saved.", { name: body.name }));
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="name" label={t("Name")} />
          <Input
            form={form}
            name="days_per_year"
            inputMode="decimal"
            label={t("Days in a year (optional)")}
            hint={t("Leave it empty for no limit.")}
          />
          <Select
            form={form}
            name="paid"
            label={t("Paid?")}
            options={[
              ["yes", t("Yes")],
              ["no", t("No")],
            ]}
          />
          {type && (
            <Select
              form={form}
              name="status"
              label={t("Offered?")}
              options={[
                ["active", t("Yes")],
                ["closed", t("No longer")],
              ]}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}
