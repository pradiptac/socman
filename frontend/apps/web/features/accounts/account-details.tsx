"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import type { ReactNode } from "react";
import { z } from "zod";

import { Done, FormDialog, Input, ReasonDialog, Select, TextArea } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { InvoiceTable, Offers, Parts, Standing, UsageView } from "@/features/subscription/view";
import { told } from "@/features/subscription/words";
import { NameAdministrator } from "@/features/recovery/recovery";
import { AskSupport } from "@/features/support/support";
import { api, call, type PlatformPayment, type Subscription, type Tenant } from "@/lib/api/client";
import { day, money, text } from "@/lib/forms";
import { formatDateTime, formatDay, formatMoney, today } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { typeNames } from "./accounts";

type Open =
  | { name: "trial"; endsOn: string }
  | { name: "reseller"; current: string }
  | { name: "payment" | "ask" | "administrator" }
  | { name: "undo"; payment: PlatformPayment };

/** A customer account as our own staff see it: what it has, uses and pays. Nothing of its records. */
export function AccountDetails({ id }: { id: string }) {
  const { can } = useCurrent();
  const path = { params: { path: { tenantId: id } } };
  const tenant = useQuery({
    queryKey: ["tenant", id],
    queryFn: async () => (await call(api.GET("/platform/tenants/{tenantId}", path))).data,
  });
  const { open, done, show, close, finish } = useDialogs<Open>();
  const billing = can("platform.billing.view");
  const bills = can("platform.billing.manage");
  return (
    <Loaded query={tenant}>
      {(account) => (
        <>
          <p className="mb-4">
            <Link href="/accounts" className="link">
              {t("Customer accounts")}
            </Link>
          </p>
          <PageHeader
            title={account.name}
            intro={t("{tenant_type}, code {code}", {
              tenant_type: typeNames[account.tenant_type],
              code: account.code,
            })}
            action={
              <>
                {can("platform.support.request") && (
                  <Button onClick={() => show({ name: "ask" })}>{t("Ask to look inside")}</Button>
                )}
                {can("platform.recovery.request") && account.status !== "closed" && (
                  <Button onClick={() => show({ name: "administrator" })}>
                    {t("Name a new administrator")}
                  </Button>
                )}
              </>
            }
          />
          <Done message={done} />
          {account.status === "suspended" && (
            <div className="mb-6">
              <Notice tone="warning">
                {t(
                  "Suspended by our staff: {status_reason} Records can only be read, whatever is paid.",
                  { status_reason: account.status_reason },
                )}
              </Notice>
            </div>
          )}
          {billing && (
            <div className="space-y-10">
              <Plan
                tenant={account}
                manages={bills}
                onTrial={(endsOn) => show({ name: "trial", endsOn })}
                onReseller={(current) => show({ name: "reseller", current })}
                finish={finish}
              />
              <Invoices id={id} />
              <Payments
                id={id}
                action={
                  bills && (
                    <Button onClick={() => show({ name: "payment" })}>
                      {t("Enter a transfer")}
                    </Button>
                  )
                }
                onUndo={bills ? (payment) => show({ name: "undo", payment }) : undefined}
              />
            </div>
          )}
          {open?.name === "ask" && (
            <AskSupport
              tenant={account}
              onClose={close}
              onDone={() =>
                finish(t("The administrators of the account were asked. See “Support access”."))
              }
            />
          )}
          {open?.name === "administrator" && (
            <NameAdministrator
              tenant={account}
              onClose={close}
              onDone={() => finish(t("A colleague has to decide. See “Account recovery”."))}
            />
          )}
          {open?.name === "trial" && (
            <ChangeTrial
              tenant={account}
              endsOn={open.endsOn}
              onClose={close}
              onDone={() => finish(t("The end of the trial was changed."))}
            />
          )}
          {open?.name === "reseller" && (
            <ChooseReseller
              tenant={account}
              current={open.current}
              onClose={close}
              onDone={() => finish(t("Who gets the invoices was changed."))}
            />
          )}
          {open?.name === "payment" && (
            <EnterPayment
              tenant={account}
              onClose={close}
              onDone={() =>
                finish(t("The transfer was entered. It paid the oldest open invoices first."))
              }
            />
          )}
          {open?.name === "undo" && (
            <ReasonDialog
              title={t("Take back transfer {reference}?", { reference: open.payment.reference })}
              confirm={t("Take back transfer")}
              onClose={close}
              onSave={async (reason) => {
                await call(
                  api.POST("/platform/payments/{paymentId}/cancel", {
                    params: { path: { paymentId: open.payment.id } },
                    body: { reason },
                  }),
                );
                await finish(t("The transfer was taken back."));
              }}
            >
              <p>
                {t(
                  "For a transfer that was entered wrongly. Invoices that it paid are open again, and it stays in the list as cancelled.",
                )}
              </p>
            </ReasonDialog>
          )}
        </>
      )}
    </Loaded>
  );
}

function Plan({
  tenant,
  manages,
  onTrial,
  onReseller,
  finish,
}: {
  tenant: Tenant;
  manages: boolean;
  onTrial: (endsOn: string) => void;
  onReseller: (current: string) => void;
  finish: (message: string) => Promise<unknown>;
}) {
  const path = { params: { path: { tenantId: tenant.id } } };
  const subscription = useQuery({
    queryKey: ["account-subscription", tenant.id],
    queryFn: async () =>
      (await call(api.GET("/platform/tenants/{tenantId}/subscription", path))).data,
  });
  const usage = useQuery({
    queryKey: ["account-usage", tenant.id],
    queryFn: async () => (await call(api.GET("/platform/tenants/{tenantId}/usage", path))).data,
  });
  if (tenant.tenant_type === "reseller") {
    return (
      <Notice>
        {t(
          "A reseller pays for the accounts that came through it. To add one, open that account and choose this reseller there.",
        )}
      </Notice>
    );
  }
  return (
    <Loaded query={subscription}>
      {(s) => (
        <>
          <Section
            title={t("Plan")}
            action={
              manages &&
              s.status !== "included" && (
                <>
                  {!s.plan_name && s.trial_ends_on && (
                    <Button onClick={() => onTrial(s.trial_ends_on!)}>
                      {t("Change the trial")}
                    </Button>
                  )}
                  <Button onClick={() => onReseller(s.reseller_id ?? "")}>
                    {t("Choose who gets the invoices")}
                  </Button>
                </>
              )
            }
          >
            <Standing of={s} />
          </Section>
          {s.status !== "included" && (
            <Offers
              of={s}
              onChoose={
                manages
                  ? async (offer) => {
                      await call(
                        api.PUT("/platform/tenants/{tenantId}/subscription", {
                          ...path,
                          body: { plan_id: offer.plan_id, term: offer.term, version: s.version },
                        }),
                      );
                      await finish(
                        t("{name} was chosen for {name2}.", {
                          name: offer.name,
                          name2: tenant.name,
                        }),
                      );
                    }
                  : undefined
              }
            />
          )}
          <Parts of={s} />
          <Loaded query={usage}>{(u) => <UsageView of={u} />}</Loaded>
          <Told notices={s.told} />
        </>
      )}
    </Loaded>
  );
}

function Told({ notices }: { notices: Subscription["told"] }) {
  if (notices.length === 0) return null;
  return (
    <Section title={t("What the customer was told by email")}>
      <Panel>
        <ul className="divide-y divide-border">
          {notices.map((n, i) => (
            <li key={i} className="flex flex-wrap justify-between gap-x-6 px-4 py-3">
              <span className="font-medium">{told[n.kind] ?? n.kind}</span>
              <span className="text-muted-foreground">{formatDateTime(n.at)}</span>
            </li>
          ))}
        </ul>
      </Panel>
    </Section>
  );
}

function Invoices({ id }: { id: string }) {
  const invoices = usePages(["platform-invoices", "of", id], (cursor) =>
    call(api.GET("/platform/invoices", { params: { query: { cursor, customer_id: id } } })),
  );
  return (
    <Section title={t("Invoices")}>
      <Loaded query={invoices}>
        {(rows) => (
          <Panel>
            <InvoiceTable rows={rows} customers href={(invoice) => `/invoices/${invoice}`} />
            <LoadMore query={invoices} words={t("Show earlier invoices")} />
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

function Payments({
  id,
  action,
  onUndo,
}: {
  id: string;
  action: ReactNode;
  onUndo?: (payment: PlatformPayment) => void;
}) {
  const payments = usePages(["platform-payments", id], (cursor) =>
    call(
      api.GET("/platform/tenants/{tenantId}/payments", {
        params: { path: { tenantId: id }, query: { cursor } },
      }),
    ),
  );
  return (
    <Section title={t("Transfers received")} action={action}>
      <Loaded query={payments}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("No transfer was entered.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Reference")}</th>
                    <th scope="col">{t("Received")}</th>
                    <th scope="col" className="amount">
                      {t("Amount")}
                    </th>
                    <th scope="col" className="amount">
                      {t("Not used yet")}
                    </th>
                    <th scope="col">
                      <span className="sr-only">{t("Actions")}</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((p) => (
                    <tr key={p.id}>
                      <td>
                        <p className="font-semibold">{p.reference}</p>
                        <p className="text-sm text-muted-foreground">
                          {t("Entered by {created_by_name}", {
                            created_by_name: p.created_by_name,
                          })}
                        </p>
                      </td>
                      <td data-label={t("Received")}>{formatDay(p.received_on)}</td>
                      <td data-label={t("Amount")} className="amount">
                        {formatMoney(p.amount_minor, p.currency)}
                      </td>
                      <td data-label={t("Not used yet")} className="amount">
                        {p.cancel_reason ? "" : formatMoney(p.left_minor, p.currency)}
                      </td>
                      <td className="sm:text-right">
                        {p.cancel_reason ? (
                          <>
                            <Badge>{t("Cancelled")}</Badge>
                            <p className="mt-1 text-sm text-muted-foreground">{p.cancel_reason}</p>
                          </>
                        ) : (
                          onUndo && (
                            <Button variant="quiet" onClick={() => onUndo(p)}>
                              {t("Take back")}
                              <span className="sr-only"> {p.reference}</span>
                            </Button>
                          )
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={payments} words={t("Show earlier transfers")} />
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

const trialForm = z.object({ ends_on: day, reason: text(500) });

function ChangeTrial({
  tenant,
  endsOn,
  onClose,
  onDone,
}: {
  tenant: Tenant;
  endsOn: string;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={t("Change the trial of {name}", { name: tenant.name })}
      schema={trialForm}
      defaults={{ ends_on: endsOn, reason: "" }}
      save={t("Save")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.PUT("/platform/tenants/{tenantId}/trial", {
            params: { path: { tenantId: tenant.id } },
            body,
          }),
        );
        await onDone();
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="ends_on" label={t("Last day of the trial")} type="date" />
          <TextArea form={form} name="reason" label={t("Reason")} rows={3} />
        </>
      )}
    </FormDialog>
  );
}

const resellerForm = z.object({ reseller_id: z.string().transform((value) => value || null) });

function ChooseReseller({
  tenant,
  current,
  onClose,
  onDone,
}: {
  tenant: Tenant;
  current: string;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  const resellers = useQuery({
    queryKey: ["resellers"],
    queryFn: async () => (await call(api.GET("/platform/resellers"))).data,
  });
  if (!resellers.data) return null;
  return (
    <FormDialog
      title={t("Who gets the invoices of {name}?", { name: tenant.name })}
      schema={resellerForm}
      defaults={{ reseller_id: current }}
      save={t("Save")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.PUT("/platform/tenants/{tenantId}/reseller", {
            params: { path: { tenantId: tenant.id } },
            body,
          }),
        );
        await onDone();
      }}
    >
      {(form) => (
        <Select
          form={form}
          name="reseller_id"
          label={t("Invoices go to")}
          hint={t(
            "This counts from the next invoice. Those that were sent stay with whoever got them.",
          )}
          empty={t("{name} itself", { name: tenant.name })}
          options={resellers.data.map((r) => [r.id, t("{name}, as reseller", { name: r.name })])}
        />
      )}
    </FormDialog>
  );
}

function EnterPayment({
  tenant,
  onClose,
  onDone,
}: {
  tenant: Tenant;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  const schema = z.object({
    amount_minor: money(tenant.default_currency),
    received_on: day,
    reference: text(100),
  });
  return (
    <FormDialog
      title={t("Transfer from {name}", { name: tenant.name })}
      schema={schema}
      defaults={{ amount_minor: "", received_on: today(), reference: "" }}
      save={t("Enter transfer")}
      onClose={onClose}
      onSave={async (body, key) => {
        await call(
          api.POST("/platform/tenants/{tenantId}/payments", {
            params: { path: { tenantId: tenant.id }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        await onDone();
      }}
    >
      {(form) => (
        <>
          <Input
            form={form}
            name="amount_minor"
            label={t("Amount in {default_currency}", { default_currency: tenant.default_currency })}
            inputMode="decimal"
          />
          <Input form={form} name="received_on" label={t("Received on")} type="date" />
          <Input
            form={form}
            name="reference"
            label={t("Reference")}
            hint={t("As it stands on the bank statement.")}
          />
        </>
      )}
    </FormDialog>
  );
}
