"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Badge, Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type MaintenancePlan, type NewMaintenancePlan } from "@/lib/api/client";
import { chosen, day, optionalText, text } from "@/lib/forms";
import { formatDay, today } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { AssetField, type ChosenAsset } from "./asset-field";
import { categoryChoices, useCategories } from "./settings-data";
import { MaintenanceTabs } from "./tabs";
import { useTeams } from "./teams";
import { howOften, linesOf, planUnits } from "./words";

type Open = { name: "add" } | { name: "edit" | "pause" | "resume"; plan: MaintenancePlan };

export function Plans() {
  const { may, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const plans = useQuery({
    queryKey: ["plans", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/maintenance-plans", { params: { path: { societyId } } }),
        )
      ).data,
  });
  const manages = may("maintenance.plan.manage");
  const setStatus = (plan: MaintenancePlan, status: MaintenancePlan["status"]) =>
    call(
      api.PATCH("/maintenance-plans/{planId}", {
        params: { path: { planId: plan.id } },
        body: {
          title: plan.title,
          instructions: plan.instructions,
          category_id: plan.category_id,
          asset_id: plan.asset_id,
          place: plan.place,
          assignee_id: plan.assignee_id,
          checklist: plan.checklist,
          every: plan.every,
          unit: plan.unit,
          first_on: plan.first_on,
          days_to_finish: plan.days_to_finish,
          version: plan.version,
          status,
        },
      }),
    );
  return (
    <>
      <MaintenanceTabs />
      <PageHeader
        title={t("Regular work")}
        intro={t(
          "Services and inspections that come round again. On the morning of the day, the work appears for the team by itself.",
        )}
        action={
          manages && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              {t("Plan regular work")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={plans}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {t(
                  "Nothing is planned yet. Start with what the law or a contract asks for, such as the inspection of a lift.",
                )}
              </Empty>
            ) : (
              <PlanList rows={rows} onShow={manages ? show : undefined} />
            )}
          </Panel>
        )}
      </Loaded>
      {(open?.name === "add" || open?.name === "edit") && (
        <PlanForm
          plan={open.name === "edit" ? open.plan : undefined}
          onClose={close}
          onDone={finish}
        />
      )}
      {(open?.name === "pause" || open?.name === "resume") && (
        <ActionDialog
          title={
            open.name === "pause"
              ? t("Pause “{title}”?", { title: open.plan.title })
              : t("Go on with “{title}”?", { title: open.plan.title })
          }
          confirm={open.name === "pause" ? t("Pause") : t("Go on")}
          tone={open.name === "pause" ? "danger" : "primary"}
          onClose={close}
          onSave={async () => {
            await setStatus(open.plan, open.name === "pause" ? "paused" : "active");
            await finish(
              open.name === "pause"
                ? t("The regular work is paused.")
                : t("The regular work goes on."),
            );
          }}
        >
          <p>
            {open.name === "pause"
              ? t("No new work appears until you go on with it. Work that is already there stays.")
              : t(
                  "The next work appears on the next day that fits, not for the days that have passed.",
                )}
          </p>
        </ActionDialog>
      )}
    </>
  );
}

export function PlanList({
  rows,
  onShow,
}: {
  rows: MaintenancePlan[];
  onShow?: (open: Open) => void;
}) {
  return (
    <ul className="divide-y divide-border">
      {rows.map((plan) => (
        <li key={plan.id} className="px-4 py-3">
          <div className="flex flex-wrap items-center justify-between gap-x-6">
            <p className="flex flex-wrap items-center gap-x-3">
              <span className="font-semibold">{plan.title}</span>
              {plan.status === "paused" && <Badge>{t("Paused")}</Badge>}
            </p>
            {onShow && (
              <div className="flex flex-wrap gap-x-4">
                <Button variant="quiet" onClick={() => onShow({ name: "edit", plan })}>
                  {t("Edit")}
                  <span className="sr-only"> {plan.title}</span>
                </Button>
                <Button
                  variant="quiet"
                  onClick={() =>
                    onShow({ name: plan.status === "active" ? "pause" : "resume", plan })
                  }
                >
                  {plan.status === "active" ? t("Pause") : t("Go on")}
                  <span className="sr-only"> {plan.title}</span>
                </Button>
              </div>
            )}
          </div>
          <p>
            {howOften(plan)}
            {plan.status === "active" &&
              t(", next on {next_on}", { next_on: formatDay(plan.next_on) })}
          </p>
          <p className="text-sm text-muted-foreground">
            {[
              plan.asset_name,
              plan.place,
              plan.category_name,
              plan.assignee_name
                ? t("goes to {assignee_name}", { assignee_name: plan.assignee_name })
                : t("the team decides who does it"),
              plan.checklist.length > 0 &&
                (plan.checklist.length === 1
                  ? t("1 step")
                  : t("{count} steps", { count: plan.checklist.length })),
            ]
              .filter(Boolean)
              .join(", ")}
          </p>
        </li>
      ))}
    </ul>
  );
}

const between = (from: number, to: number) => {
  const message = t("Enter a number from {from} to {to}.", { from, to });
  return z
    .string()
    .trim()
    .regex(/^\d+$/, message)
    .transform(Number)
    .refine((value) => value >= from && value <= to, message);
};

const planForm = z.object({
  title: text(120),
  category_id: chosen(say("Choose a kind.")),
  place: optionalText(120),
  assignee_id: z.string().transform((value) => value || null),
  every: between(1, 365),
  unit: z.enum(codesOf(planUnits)),
  first_on: day,
  days_to_finish: between(1, 90),
  instructions: optionalText(5000),
  checklist: z.string().transform(linesOf),
});

function PlanForm({
  plan,
  onClose,
  onDone,
}: {
  plan?: MaintenancePlan;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const { societyId } = useCurrent();
  const categories = useCategories();
  const teams = useTeams();
  const [asset, setAsset] = useState<ChosenAsset | null>(
    plan?.asset_id ? { id: plan.asset_id, name: plan.asset_name ?? "" } : null,
  );
  if (!categories.data || !teams.data) return null;
  /** The people who get work of this kind, and whoever has it now. */
  const people = (categoryId: string): [string, string][] => {
    const team = categories.data.find((category) => category.id === categoryId)?.department_id;
    const members = teams.data.find((row) => row.id === team)?.members ?? [];
    const names = new Map(members.map((member) => [member.user_id, member.display_name]));
    if (plan?.assignee_id && categoryId === plan.category_id) {
      names.set(plan.assignee_id, plan.assignee_name ?? t("Someone who left"));
    }
    return [...names];
  };
  return (
    <FormDialog
      title={plan ? t("Edit “{title}”", { title: plan.title }) : t("Plan regular work")}
      schema={planForm}
      defaults={{
        title: plan?.title ?? "",
        category_id: plan?.category_id ?? "",
        place: plan?.place ?? "",
        assignee_id: plan?.assignee_id ?? "",
        every: String(plan?.every ?? 1),
        unit: plan?.unit ?? "month",
        first_on: plan?.first_on ?? "",
        days_to_finish: String(plan?.days_to_finish ?? 3),
        instructions: plan?.instructions ?? "",
        checklist: plan?.checklist.join("\n") ?? "",
      }}
      save={plan ? t("Save changes") : t("Plan it")}
      onClose={onClose}
      onSave={async (values, key) => {
        const body: NewMaintenancePlan = { ...values, asset_id: asset?.id ?? null };
        if (plan) {
          await call(
            api.PATCH("/maintenance-plans/{planId}", {
              params: { path: { planId: plan.id } },
              body: { ...body, status: plan.status, version: plan.version },
            }),
          );
          return onDone(t("The changes were saved. They count from the next time on."));
        }
        await call(
          api.POST("/societies/{societyId}/maintenance-plans", {
            params: { path: { societyId }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        return onDone(t("“{title}” is planned.", { title: values.title }));
      }}
    >
      {(form) => (
        <>
          <Input
            form={form}
            name="title"
            label={t("What has to be done")}
            hint={t("Such as Service the water pump.")}
          />
          <Select
            form={form}
            name="category_id"
            label={t("Kind of request")}
            hint={t("It decides which team gets the work.")}
            empty={t("Choose one")}
            options={categoryChoices(categories.data, plan?.category_id)}
            onPick={() => form.setValue("assignee_id", "")}
          />
          <AssetField value={asset} onChange={setAsset} />
          <Input
            form={form}
            name="place"
            label={asset ? t("Place (optional)") : t("Place")}
            hint={t("Needed when no equipment is chosen.")}
          />
          <div className="grid grid-cols-2 gap-4">
            <Input form={form} name="every" inputMode="numeric" label={t("Every")} />
            <Select
              form={form}
              name="unit"
              label={t("Days, weeks or months")}
              options={choices(planUnits)}
            />
            <Input
              form={form}
              name="first_on"
              type="date"
              min={plan ? undefined : today()}
              label={t("First on")}
            />
            <Input
              form={form}
              name="days_to_finish"
              inputMode="numeric"
              label={t("Working days to finish")}
            />
          </div>
          <Select
            form={form}
            name="assignee_id"
            label={t("Who does it")}
            empty={t("The team decides each time")}
            options={people(form.watch("category_id"))}
          />
          <TextArea
            form={form}
            name="checklist"
            label={t("Checklist (optional)")}
            hint={t(
              "One step on each line. All of them have to be gone through before the work is finished.",
            )}
            rows={4}
          />
          <TextArea form={form} name="instructions" label={t("Instructions (optional)")} rows={3} />
        </>
      )}
    </FormDialog>
  );
}
