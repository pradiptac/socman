"use client";

import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { Checks, Done, FormDialog, Input, Select, TextArea } from "@/components/forms";
import {
  Button,
  Empty,
  Facts,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { api, call, type BillingSettings, type Plan, type PlanCatalogue } from "@/lib/api/client";
import { currency, minorUnits, optionalText, text, wholeNumber } from "@/lib/forms";
import { decimals, formatMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { terms } from "./words";

type Open =
  { name: "plan" | "price"; plan: Plan } | { name: "invoices"; settings: BillingSettings };

const settingsKey = ["billing-settings"];
export const useBillingSettings = () =>
  useQuery({
    queryKey: settingsKey,
    queryFn: async () => (await call(api.GET("/platform/billing-settings"))).data,
  });

export const usePlans = () =>
  useQuery({
    queryKey: ["plans"],
    queryFn: async () => (await call(api.GET("/platform/plans"))).data,
  });

/** What we offer, what it costs, and what stands on our invoices. */
export function Pricing() {
  const { can } = useCurrent();
  const plans = usePlans();
  const settings = useBillingSettings();
  const { open, done, show, close, finish } = useDialogs<Open>();
  return (
    <>
      <PageHeader
        title={t("Plans and prices")}
        intro={t("What each plan includes, what it costs, and what stands on the invoices.")}
      />
      <Done message={done} />
      <Loaded query={settings}>
        {(s) => (
          <div className="space-y-10">
            {!s.seller_name && (
              <Notice tone="warning">
                {t(
                  "Prices can be entered once the invoices have a sender. Fill in “On the invoices” below.",
                )}
              </Notice>
            )}
            <Loaded query={plans}>
              {(catalogue) => (
                <>
                  {catalogue.plans.map((plan) => (
                    <PlanPart
                      key={plan.id}
                      plan={plan}
                      catalogue={catalogue}
                      onChange={
                        can("platform.plan.manage") ? () => show({ name: "plan", plan }) : undefined
                      }
                      onPrice={
                        can("platform.plan.manage") && s.seller_name
                          ? () => show({ name: "price", plan })
                          : undefined
                      }
                    />
                  ))}
                  {open?.name === "plan" && (
                    <ChangePlan
                      plan={open.plan}
                      catalogue={catalogue}
                      onClose={close}
                      onDone={(name) => finish(t("{name} was changed.", { name }))}
                    />
                  )}
                </>
              )}
            </Loaded>
            <Section
              title={t("On the invoices")}
              action={
                can("platform.plan.manage") && (
                  <Button onClick={() => show({ name: "invoices", settings: s })}>
                    {t("Change")}
                  </Button>
                )
              }
            >
              <Panel className="space-y-6 p-6">
                <Facts
                  items={[
                    [t("Sender"), s.seller_name ?? t("Not entered yet")],
                    [t("First invoice number"), `${s.number_prefix}000001`],
                    [t("Trial"), t("{trial_days} days", { trial_days: s.trial_days })],
                    [
                      t("To pay within"),
                      t("{pay_within_days} days", { pay_within_days: s.pay_within_days }),
                    ],
                    [
                      t("After that, everything works for"),
                      t("{grace_days} days", { grace_days: s.grace_days }),
                    ],
                  ]}
                />
                {s.seller_address && (
                  <div>
                    <h3 className="text-sm text-muted-foreground">{t("Address")}</h3>
                    <Prose>{s.seller_address}</Prose>
                  </div>
                )}
                {s.how_to_pay && (
                  <div>
                    <h3 className="text-sm text-muted-foreground">{t("How to pay")}</h3>
                    <Prose>{s.how_to_pay}</Prose>
                  </div>
                )}
                <p className="text-sm text-muted-foreground">
                  {t(
                    "No tax is added. That waits for the rates and the wording from your accountant.",
                  )}
                </p>
              </Panel>
            </Section>
          </div>
        )}
      </Loaded>
      {open?.name === "price" && (
        <NewPrice
          plan={open.plan}
          onClose={close}
          onDone={() => finish(t("The price of {name} was entered.", { name: open.plan.name }))}
        />
      )}
      {open?.name === "invoices" && (
        <ChangeSettings
          settings={open.settings}
          onClose={close}
          onDone={() => finish(t("The changes were saved."))}
        />
      )}
    </>
  );
}

function PlanPart({
  plan,
  catalogue,
  onChange,
  onPrice,
}: {
  plan: Plan;
  catalogue: PlanCatalogue;
  onChange?: () => void;
  onPrice?: () => void;
}) {
  const parts = catalogue.modules.filter((m) => m.always || plan.modules.includes(m.code));
  return (
    <Section
      title={plan.name}
      action={
        <>
          {onPrice && (
            <Button onClick={onPrice}>
              {t("Enter a price")}
              <span className="sr-only"> {t("for {name}", { name: plan.name })}</span>
            </Button>
          )}
          {onChange && (
            <Button onClick={onChange}>
              {t("Change")}
              <span className="sr-only"> {plan.name}</span>
            </Button>
          )}
        </>
      }
    >
      <Panel>
        <div className="space-y-3 p-4">
          <p>{plan.description}</p>
          <ul
            aria-label={t("Included in {name}", { name: plan.name })}
            className="flex flex-wrap gap-2"
          >
            {parts.map((m) => (
              <li key={m.code} className="rounded bg-muted px-2 py-0.5 text-sm font-medium">
                {m.name}
              </li>
            ))}
          </ul>
        </div>
        {plan.prices.length === 0 ? (
          <div className="border-t border-border">
            <Empty>{t("No price was entered yet, so nobody can choose this plan.")}</Empty>
          </div>
        ) : (
          <table className="table border-t border-border">
            <thead>
              <tr>
                <th scope="col">{t("Paid")}</th>
                <th scope="col">{t("Currency")}</th>
                <th scope="col" className="amount">
                  {t("Unit, each month")}
                </th>
                <th scope="col" className="amount">
                  {t("Society, at least each month")}
                </th>
              </tr>
            </thead>
            <tbody>
              {plan.prices.map((p) => (
                <tr key={p.currency + p.term}>
                  <td>{terms[p.term]}</td>
                  <td data-label={t("Currency")}>{p.currency}</td>
                  <td data-label={t("Unit, each month")} className="amount">
                    {formatMoney(p.unit_minor, p.currency)}
                  </td>
                  <td data-label={t("Society, at least each month")} className="amount">
                    {formatMoney(p.minimum_minor, p.currency)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Panel>
    </Section>
  );
}

const planForm = z.object({
  name: text(60),
  description: text(300),
  modules: z.array(z.string()),
});

function ChangePlan({
  plan,
  catalogue,
  onClose,
  onDone,
}: {
  plan: Plan;
  catalogue: PlanCatalogue;
  onClose: () => void;
  onDone: (name: string) => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={t("Change {name}", { name: plan.name })}
      schema={planForm}
      defaults={{ name: plan.name, description: plan.description, modules: plan.modules }}
      save={t("Save changes")}
      onClose={onClose}
      onSave={async (values) => {
        await call(
          api.PUT("/platform/plans/{planId}", {
            params: { path: { planId: plan.id } },
            body: { ...values, version: plan.version },
          }),
        );
        await onDone(values.name);
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="name" label={t("Name")} />
          <TextArea form={form} name="description" label={t("Description")} rows={3} />
          <Checks
            form={form}
            name="modules"
            label={t("Includes")}
            hint={t(
              "What you add works at once for everyone with this plan. What you take out goes on until the period they have paid for is over.",
            )}
            options={catalogue.modules.filter((m) => !m.always).map((m) => [m.code, m.name])}
          />
        </>
      )}
    </FormDialog>
  );
}

// Which amounts are possible depends on the currency in the same form.
const priceForm = z
  .object({
    currency,
    term: z.enum(["monthly", "yearly"]),
    unit_minor: z.string(),
    minimum_minor: z.string(),
  })
  .transform((values, ctx) => {
    const amount = (field: "unit_minor" | "minimum_minor", required: boolean) => {
      const minor = minorUnits(values[field], values.currency);
      if (minor === undefined || (minor === null && required)) {
        const example = decimals(values.currency) ? "12.50" : "12";
        ctx.addIssue({
          code: "custom",
          path: [field],
          message: t("Enter an amount, such as {example}.", { example }),
        });
      }
      return minor ?? 0;
    };
    return {
      ...values,
      unit_minor: amount("unit_minor", true),
      minimum_minor: amount("minimum_minor", false),
    };
  });

function NewPrice({
  plan,
  onClose,
  onDone,
}: {
  plan: Plan;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={t("Price of {name}", { name: plan.name })}
      schema={priceForm}
      defaults={{ currency: "INR", term: "monthly", unit_minor: "", minimum_minor: "" }}
      save={t("Enter price")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/platform/plans/{planId}/prices", {
            params: { path: { planId: plan.id } },
            body,
          }),
        );
        await onDone();
      }}
    >
      {(form) => (
        <>
          <p>
            {t(
              "It counts for everyone who starts with this plan, and for the others from their next period. Invoices that were sent stay as they are.",
            )}
          </p>
          <div className="grid gap-4 sm:grid-cols-2">
            <Select
              form={form}
              name="term"
              label={t("Paid")}
              options={[
                ["monthly", terms.monthly],
                ["yearly", terms.yearly],
              ]}
            />
            <Input form={form} name="currency" label={t("Currency")} maxLength={3} />
          </div>
          <Input
            form={form}
            name="unit_minor"
            label={t("For one unit each month")}
            hint={t("Without tax. Also when it is paid yearly, this is the price for one month.")}
            inputMode="decimal"
          />
          <Input
            form={form}
            name="minimum_minor"
            label={t("A society pays at least, each month")}
            hint={t("Leave it empty if there is no minimum.")}
            inputMode="decimal"
          />
        </>
      )}
    </FormDialog>
  );
}

const settingsForm = z.object({
  seller_name: text(200),
  seller_address: text(500),
  how_to_pay: text(500),
  number_prefix: optionalText(10).transform((value) => value ?? ""),
  trial_days: wholeNumber(180),
  pay_within_days: wholeNumber(90),
  grace_days: wholeNumber(90),
});

function ChangeSettings({
  settings: s,
  onClose,
  onDone,
}: {
  settings: BillingSettings;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={t("On the invoices")}
      schema={settingsForm}
      defaults={{
        seller_name: s.seller_name ?? "",
        seller_address: s.seller_address ?? "",
        how_to_pay: s.how_to_pay ?? "",
        number_prefix: s.number_prefix,
        trial_days: String(s.trial_days),
        pay_within_days: String(s.pay_within_days),
        grace_days: String(s.grace_days),
      }}
      save={t("Save changes")}
      onClose={onClose}
      onSave={async (values) => {
        await call(
          api.PUT("/platform/billing-settings", { body: { ...values, version: s.version } }),
        );
        await onDone();
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="seller_name" label={t("Name of your company")} />
          <TextArea form={form} name="seller_address" label={t("Address")} rows={3} />
          <TextArea
            form={form}
            name="how_to_pay"
            label={t("How to pay")}
            hint={t("The bank account for transfers, as it should stand on each invoice.")}
            rows={4}
          />
          <Input
            form={form}
            name="number_prefix"
            label={t("Invoice numbers begin with")}
            hint={t("The numbers go on by themselves.")}
          />
          <div className="grid items-end gap-4 sm:grid-cols-3">
            <Input form={form} name="trial_days" label={t("Days of trial")} inputMode="numeric" />
            <Input
              form={form}
              name="pay_within_days"
              label={t("Days to pay")}
              inputMode="numeric"
            />
            <Input form={form} name="grace_days" label={t("Days after that")} inputMode="numeric" />
          </div>
          <p className="text-sm text-muted-foreground">
            {t(
              "In the days after that everything still works. Then records can only be read. The gate keeps working in any case.",
            )}
          </p>
        </>
      )}
    </FormDialog>
  );
}
