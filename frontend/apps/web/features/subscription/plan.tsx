"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";

import { Done } from "@/components/forms";
import { Loaded, LoadMore, PageHeader, Panel, Section } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { formatDay } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { InvoiceTable, Offers, Parts, Standing, StatusBadge, UsageView } from "./view";
import { planAndTerm } from "./words";

const useAccount = () => useCurrent().me.context.tenant_id!;

export function useSubscription(enabled = true) {
  const { me } = useCurrent();
  const tenantId = me.context.tenant_id ?? "";
  return useQuery({
    queryKey: ["subscription", tenantId],
    enabled,
    queryFn: async () =>
      (await call(api.GET("/tenants/{tenantId}/subscription", { params: { path: { tenantId } } })))
        .data,
  });
}

/** What an account has, uses and pays. For a reseller first of all: the customers. */
export function PlanAndInvoices() {
  const { can } = useCurrent();
  const tenantId = useAccount();
  const path = { params: { path: { tenantId } } };
  const subscription = useSubscription();
  const customers = useQuery({
    queryKey: ["customers", tenantId],
    queryFn: async () => (await call(api.GET("/tenants/{tenantId}/customers", path))).data,
  });
  const usage = useQuery({
    queryKey: ["usage", tenantId],
    queryFn: async () => (await call(api.GET("/tenants/{tenantId}/usage", path))).data,
  });
  const { done, finish } = useDialogs();
  return (
    <>
      <PageHeader
        title={t("Plan and invoices")}
        intro={t("What this account can use, how many units it has, and what it pays.")}
      />
      <Done message={done} />
      <Loaded query={customers}>
        {(sold) => (
          <div className="space-y-10">
            {sold.length > 0 && (
              <Section title={t("Your customers")}>
                <Panel>
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">{t("Customer")}</th>
                        <th scope="col">{t("Plan")}</th>
                        <th scope="col" className="amount">
                          {t("Units")}
                        </th>
                        <th scope="col">{t("State")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {sold.map((c) => (
                        <tr key={c.id}>
                          <td>
                            <Link href={`/plan/customers/${c.id}`} className="link">
                              {c.name}
                            </Link>
                          </td>
                          <td data-label={t("Plan")}>
                            {c.plan_name ? planAndTerm(c.plan_name, c.term) : t("None yet")}
                            {c.next_plan_name && (
                              <p className="text-sm text-muted-foreground">
                                {t("Next: {next_plan_name}", { next_plan_name: c.next_plan_name })}
                              </p>
                            )}
                          </td>
                          <td data-label={t("Units")} className="amount">
                            {c.units}
                          </td>
                          <td data-label={t("State")}>
                            <StatusBadge status={c.status} />
                            {c.status === "trial" && c.trial_ends_on && (
                              <p className="mt-1 text-sm text-muted-foreground">
                                {t("Until {trial_ends_on}", {
                                  trial_ends_on: formatDay(c.trial_ends_on),
                                })}
                              </p>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </Panel>
              </Section>
            )}
            <Loaded query={subscription}>
              {(s) =>
                // A reseller without societies of its own needs no plan.
                sold.length > 0 && s.units === 0 ? null : (
                  <div className="space-y-10">
                    <Standing of={s} />
                    <Offers
                      of={s}
                      onChoose={
                        can("tenant.subscription.manage")
                          ? async (offer) => {
                              await call(
                                api.PUT("/tenants/{tenantId}/subscription", {
                                  ...path,
                                  body: {
                                    plan_id: offer.plan_id,
                                    term: offer.term,
                                    version: s.version,
                                  },
                                }),
                              );
                              await finish(t("{name} was chosen.", { name: offer.name }));
                            }
                          : undefined
                      }
                    />
                    <Parts of={s} />
                    <Loaded query={usage}>{(u) => <UsageView of={u} />}</Loaded>
                  </div>
                )
              }
            </Loaded>
            <OurInvoices customers={sold.length > 0} />
          </div>
        )}
      </Loaded>
    </>
  );
}

function OurInvoices({ customers }: { customers: boolean }) {
  const tenantId = useAccount();
  const invoices = usePages(["our-invoices", tenantId], (cursor) =>
    call(
      api.GET("/tenants/{tenantId}/subscription-invoices", {
        params: { path: { tenantId }, query: { cursor } },
      }),
    ),
  );
  return (
    <Section title={t("Invoices")}>
      <Loaded query={invoices}>
        {(rows) => (
          <Panel>
            <InvoiceTable rows={rows} customers={customers} href={(id) => `/plan/invoices/${id}`} />
            <LoadMore query={invoices} words={t("Show earlier invoices")} />
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

/** A reseller chooses for a customer. */
export function CustomerPlan({ id }: { id: string }) {
  const { can } = useCurrent();
  const tenantId = useAccount();
  const path = { params: { path: { tenantId, customerId: id } } };
  const query = useQuery({
    queryKey: ["customer-plan", id],
    queryFn: async () => {
      const [subscription, customers] = await Promise.all([
        call(api.GET("/tenants/{tenantId}/customers/{customerId}/subscription", path)),
        call(api.GET("/tenants/{tenantId}/customers", { params: { path: { tenantId } } })),
      ]);
      return {
        s: subscription.data,
        name: customers.data.find((c) => c.id === id)?.name ?? t("Customer"),
      };
    },
  });
  const { done, finish } = useDialogs();
  return (
    <Loaded query={query}>
      {({ s, name }) => (
        <>
          <p className="mb-4">
            <Link href="/plan" className="link">
              {t("Plan and invoices")}
            </Link>
          </p>
          <PageHeader
            title={name}
            intro={t("You get the invoices for this customer. They see their plan, but no prices.")}
          />
          <Done message={done} />
          <div className="space-y-10">
            <Standing of={s} />
            <Offers
              of={s}
              onChoose={
                can("tenant.subscription.manage")
                  ? async (offer) => {
                      await call(
                        api.PUT("/tenants/{tenantId}/customers/{customerId}/subscription", {
                          ...path,
                          body: { plan_id: offer.plan_id, term: offer.term, version: s.version },
                        }),
                      );
                      await finish(
                        t("{name} was chosen for {name2}.", { name: offer.name, name2: name }),
                      );
                    }
                  : undefined
              }
            />
            <Parts of={s} />
          </div>
        </>
      )}
    </Loaded>
  );
}
