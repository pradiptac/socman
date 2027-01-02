"use client";

import { Plus } from "lucide-react";
import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Badge, Button, Empty, Facts, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type Club, type ClubPlan } from "@/lib/api/client";
import { optionalMoney, optionalText, text, wholeNumber } from "@/lib/forms";
import { typedMoney } from "@/lib/format";
import { count, t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { priceWords } from "./club";
import { useFacilities, usePlans } from "./data";
import { FacilityForm } from "./facility-form";
import { InClub, useMayIn } from "./frame";
import { cancelRules, facilityKinds, periods, planKinds, planPrice } from "./words";

export function ClubSettings({ id }: { id: string }) {
  return <InClub id={id}>{(club) => <Settings club={club} />}</InClub>;
}

type Open = { name: "club" | "rules" | "facility" } | { name: "plan"; plan?: ClubPlan };

function Settings({ club }: { club: Club }) {
  const manages = useMayIn(club)("club.settings.manage");
  const openNew = useOpenNew();
  const plans = usePlans(club.id);
  const facilities = useFacilities(club.id);
  const { open, done, show, close, finish } = useDialogs<Open>();
  const save = (change: Partial<Club>) =>
    call(
      api.PATCH("/clubs/{clubId}", {
        params: { path: { clubId: club.id } },
        body: { ...clubChange(club), ...change },
      }),
    );
  return (
    <>
      <PageHeader title={t("Settings")} />
      <Done message={done} />
      <div className="space-y-10">
        <Section
          title={t("Plans")}
          action={
            manages && (
              <Button onClick={() => show({ name: "plan" })}>
                <Plus aria-hidden />
                {t("Add a plan")}
              </Button>
            )
          }
        >
          <Loaded query={plans}>
            {(rows) => (
              <Panel>
                {rows.length === 0 && (
                  <Empty>{t("There is no plan yet. People can join once there is one.")}</Empty>
                )}
                <ul className="divide-y divide-border">
                  {rows.map((plan) => (
                    <li
                      key={plan.id}
                      className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-3 sm:px-6"
                    >
                      <span>
                        <span className="font-medium">{plan.name}</span>{" "}
                        {plan.status === "closed" && <Badge>{t("Not offered")}</Badge>}
                        <span className="block text-sm text-muted-foreground">
                          {planPrice(plan, club.currency)}. {planKinds[plan.kind]}
                          {plan.max_people > 1 &&
                            t(", at most {max_people} people", { max_people: plan.max_people })}
                          .
                        </span>
                      </span>
                      {manages && (
                        <Button variant="quiet" onClick={() => show({ name: "plan", plan })}>
                          {t("Edit")}
                          <span className="sr-only"> {plan.name}</span>
                        </Button>
                      )}
                    </li>
                  ))}
                </ul>
              </Panel>
            )}
          </Loaded>
        </Section>
        <Section
          title={t("Facilities")}
          action={
            manages && (
              <Button onClick={() => show({ name: "facility" })}>
                <Plus aria-hidden />
                {t("Add a facility")}
              </Button>
            )
          }
        >
          <Loaded query={facilities}>
            {(rows) => (
              <Panel>
                {rows.length === 0 && <Empty>{t("There is none yet.")}</Empty>}
                <ul className="divide-y divide-border">
                  {rows.map((facility) => (
                    <li key={facility.id} className="px-4 py-3 sm:px-6">
                      <Link href={`/clubs/${club.id}/facilities/${facility.id}`} className="link">
                        {facility.name}
                      </Link>{" "}
                      {facility.status === "closed" && <Badge>{t("Closed")}</Badge>}
                      <span className="block text-sm text-muted-foreground">
                        {facilityKinds[facility.kind]}. {priceWords(facility, club.currency)}.
                      </span>
                    </li>
                  ))}
                </ul>
              </Panel>
            )}
          </Loaded>
        </Section>
        <Section
          title={t("Rules")}
          action={
            manages && <Button onClick={() => show({ name: "rules" })}>{t("Edit rules")}</Button>
          }
        >
          <Panel className="max-w-prose space-y-3 p-6">
            <p>
              {club.accepts_outsiders
                ? t("People from outside the society can join.")
                : t("Only residents and owners can join.")}
            </p>
            <p>
              {t(
                "Bills are due after {value}. Someone whose bill is {value2} late cannot book until it is paid.",
                {
                  value: count(club.due_days, "day", "days"),
                  value2: count(club.block_after_days, "day", "days"),
                },
              )}
            </p>
            <p>{cancelRules(club)}</p>
            <p>
              {t(
                "The first on a waiting list gets a free place by itself until {value} before the start. After that, whoever is first takes it.",
                { value: count(club.waitlist_until_hours, "hour", "hours") },
              )}
            </p>
          </Panel>
        </Section>
        <Section
          title={t("About the club")}
          action={manages && <Button onClick={() => show({ name: "club" })}>{t("Edit")}</Button>}
        >
          <Panel className="p-6">
            <Facts
              items={[
                [t("Name"), club.name],
                [t("Status"), club.status === "active" ? t("Open") : t("Closed")],
                [t("Contact"), club.contact ?? t("Not given")],
                [t("About it"), club.description ?? t("Nothing written yet")],
              ]}
            />
          </Panel>
        </Section>
      </div>
      {open?.name === "plan" && (
        <PlanForm
          club={club}
          plan={open.plan}
          onClose={close}
          onDone={() => finish(open.plan ? t("The plan was changed.") : t("The plan was added."))}
        />
      )}
      {open?.name === "facility" && (
        <FacilityForm
          clubId={club.id}
          currency={club.currency}
          onClose={close}
          onDone={(id) => openNew(`/clubs/${club.id}/facilities/${id}`)}
        />
      )}
      {open?.name === "club" && (
        <FormDialog
          title={t("Edit the club")}
          schema={aboutForm}
          defaults={{
            name: club.name,
            description: club.description ?? "",
            contact: club.contact ?? "",
            status: club.status,
          }}
          save={t("Save changes")}
          onClose={close}
          onSave={async (values) => {
            await save(values);
            await finish(t("The changes were saved."));
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="name" label={t("Name")} />
              <TextArea
                form={form}
                name="description"
                label={t("About the club (optional)")}
                rows={3}
              />
              <Input form={form} name="contact" label={t("How to reach it (optional)")} />
              <Select
                form={form}
                name="status"
                label={t("Is it open?")}
                hint={t("Nobody can join or book in a closed club. What it did stays on record.")}
                options={[
                  ["active", t("Yes")],
                  ["closed", t("No, it is closed")],
                ]}
              />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "rules" && (
        <FormDialog
          title={t("Edit rules")}
          schema={rulesForm}
          defaults={{
            outsiders: club.accepts_outsiders ? "yes" : "no",
            due_days: String(club.due_days),
            block_after_days: String(club.block_after_days),
            full_refund_hours: String(club.full_refund_hours),
            part_refund_hours: String(club.part_refund_hours),
            part_refund_percent: String(club.part_refund_percent),
            waitlist_until_hours: String(club.waitlist_until_hours),
          }}
          save={t("Save rules")}
          onClose={close}
          onSave={async ({ outsiders, ...rules }) => {
            await save({ ...rules, accepts_outsiders: outsiders === "yes" });
            await finish(t("The rules were changed."));
          }}
        >
          {(form) => (
            <>
              <Select
                form={form}
                name="outsiders"
                label={t("Who can join")}
                options={[
                  ["no", t("Residents and owners")],
                  ["yes", t("Also people from outside the society")],
                ]}
              />
              <div className="grid items-end gap-4 sm:grid-cols-2">
                <Input
                  form={form}
                  name="due_days"
                  inputMode="numeric"
                  label={t("Days to pay a bill")}
                />
                <Input
                  form={form}
                  name="block_after_days"
                  inputMode="numeric"
                  label={t("Days late before bookings stop")}
                />
                <Input
                  form={form}
                  name="full_refund_hours"
                  inputMode="numeric"
                  label={t("Full refund until, hours before")}
                />
                <Input
                  form={form}
                  name="waitlist_until_hours"
                  inputMode="numeric"
                  label={t("Waiting list moves up until, hours before")}
                />
                <Input
                  form={form}
                  name="part_refund_hours"
                  inputMode="numeric"
                  label={t("Part refund until, hours before")}
                />
                <Input
                  form={form}
                  name="part_refund_percent"
                  inputMode="numeric"
                  label={t("Percent given back then")}
                />
              </div>
              <p className="text-sm text-muted-foreground">
                {t("Bookings made before keep the refund rules that they were made under.")}
              </p>
            </>
          )}
        </FormDialog>
      )}
    </>
  );
}

const clubChange = (club: Club) => ({
  name: club.name,
  description: club.description,
  contact: club.contact,
  status: club.status,
  accepts_outsiders: club.accepts_outsiders,
  due_days: club.due_days,
  block_after_days: club.block_after_days,
  full_refund_hours: club.full_refund_hours,
  part_refund_hours: club.part_refund_hours,
  part_refund_percent: club.part_refund_percent,
  waitlist_until_hours: club.waitlist_until_hours,
  version: club.version,
});

const aboutForm = z.object({
  name: text(80),
  description: optionalText(1000),
  contact: optionalText(200),
  status: z.enum(["active", "closed"]),
});
const rulesForm = z.object({
  outsiders: z.enum(["yes", "no"]),
  due_days: wholeNumber(90),
  block_after_days: wholeNumber(365),
  full_refund_hours: wholeNumber(720),
  part_refund_hours: wholeNumber(720),
  part_refund_percent: wholeNumber(100),
  waitlist_until_hours: wholeNumber(168),
});

function PlanForm({
  club,
  plan,
  onClose,
  onDone,
}: {
  club: Club;
  plan?: ClubPlan;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={plan ? t("Edit {name}", { name: plan.name }) : t("Add a plan")}
      schema={z.object({
        name: text(80),
        description: optionalText(500),
        kind: z.enum(codesOf(planKinds)),
        period: z.enum(codesOf(periods)),
        price_minor: optionalMoney(club.currency),
        max_people: wholeNumber(100),
        status: z.enum(["active", "closed"]),
      })}
      defaults={{
        name: plan?.name ?? "",
        description: plan?.description ?? "",
        kind: plan?.kind ?? "individual",
        period: plan?.period ?? "month",
        price_minor: plan ? typedMoney(plan.price_minor, club.currency) : "",
        max_people: String(plan?.max_people ?? 1),
        status: plan?.status ?? "active",
      }}
      save={plan ? t("Save changes") : t("Add plan")}
      onClose={onClose}
      onSave={async ({ kind, period, status, ...values }) => {
        const body = {
          ...values,
          price_minor: values.price_minor ?? 0,
          max_people: (plan?.kind ?? kind) === "individual" ? 1 : values.max_people,
        };
        await call(
          plan
            ? api.PATCH("/club-plans/{clubPlanId}", {
                params: { path: { clubPlanId: plan.id } },
                body: { ...body, status, version: plan.version },
              })
            : api.POST("/clubs/{clubId}/plans", {
                params: { path: { clubId: club.id } },
                body: { ...body, kind, period },
              }),
        );
        await onDone();
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="name" label={t("Name")} />
          <Input form={form} name="description" label={t("What it includes (optional)")} />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            {!plan && (
              <>
                <Select
                  form={form}
                  name="kind"
                  label={t("For")}
                  options={choices(planKinds)}
                  onPick={(kind) => form.setValue("max_people", kind === "individual" ? "1" : "5")}
                />
                <Select
                  form={form}
                  name="period"
                  label={t("Runs for")}
                  options={choices(periods)}
                />
              </>
            )}
            <Input
              form={form}
              name="price_minor"
              inputMode="decimal"
              label={t("Price in {currency}", { currency: club.currency })}
              hint={t("Empty if it is free.")}
            />
            {form.watch("kind") !== "individual" && (
              <Input
                form={form}
                name="max_people"
                inputMode="numeric"
                label={t("People at most")}
              />
            )}
            {plan && (
              <Select
                form={form}
                name="status"
                label={t("Can people choose it?")}
                options={[
                  ["active", t("Yes")],
                  ["closed", t("No longer")],
                ]}
              />
            )}
          </div>
          {plan && (
            <p className="text-sm text-muted-foreground">
              {t("A new price counts from the next renewal. What is billed already stays.")}
            </p>
          )}
        </>
      )}
    </FormDialog>
  );
}
