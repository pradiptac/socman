"use client";

import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { Done, FormDialog, Input } from "@/components/forms";
import { Button, Loaded, Notice, PageHeader, Panel } from "@/components/ui";
import { api, call, type Retention } from "@/lib/api/client";
import { formatDate } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { DocumentTabs } from "./frame";
import { inYears } from "./words";

const months = z
  .string()
  .trim()
  .regex(/^\d+$/, say("Enter a number of months from 1 to 240."))
  .transform(Number)
  .refine((n) => n >= 1 && n <= 240, say("Enter a number of months from 1 to 240."));

const periods = z.object({
  visitor_months: months,
  incident_months: months,
  maintenance_months: months,
  account_months: months,
});

const kinds: () => [
  keyof z.input<typeof periods>,
  string,
  (older: Retention["older"]) => number,
][] = () => [
  [
    "visitor_months",
    t("Visits at the gates, and what readers noticed"),
    (older) => older.visits + older.device_events,
  ],
  ["incident_months", t("Incidents"), (older) => older.incidents],
  ["maintenance_months", t("Maintenance requests"), (older) => older.tickets],
  ["account_months", t("Entries in the accounts"), (older) => older.journals],
];

export function RetentionPeriods() {
  const { me, may, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: "edit"; periods: Retention }>();
  const params = { path: { societyId } };
  const query = useQuery({
    queryKey: ["retention", societyId],
    queryFn: async () => (await call(api.GET("/societies/{societyId}/retention", { params }))).data,
  });
  return (
    <>
      <DocumentTabs />
      <Loaded query={query}>
        {(kept) => (
          <>
            <PageHeader
              title={t("How long records are kept")}
              intro={
                kept.updated_at
                  ? t("Set by {society_name} on {updated_at}.", {
                      society_name: me.context.society_name,
                      updated_at: formatDate(kept.updated_at),
                    })
                  : t("These are the usual periods. You can choose others.")
              }
              action={
                may("documents.retention.manage") && (
                  <Button onClick={() => show({ name: "edit", periods: kept })}>
                    {t("Change the periods")}
                  </Button>
                )
              }
            />
            <Done message={done} />
            <div className="space-y-6">
              <Notice tone="warning">
                {t(
                  "Nothing is deleted yet. That starts only after a lawyer has confirmed these periods.",
                )}
              </Notice>
              <Panel className="max-w-3xl">
                <table className="table">
                  <thead>
                    <tr>
                      <th scope="col">{t("Records")}</th>
                      <th scope="col">{t("Kept for")}</th>
                      <th scope="col" className="amount">
                        {t("Older than that today")}
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {kinds().map(([name, words, older]) => (
                      <tr key={name}>
                        <td className="font-medium">{words}</td>
                        <td data-label={t("Kept for")}>{inYears(kept[name])}</td>
                        <td data-label={t("Older than that today")} className="amount">
                          {older(kept.older)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </Panel>
            </div>
            {open && (
              <FormDialog
                title={t("How long records are kept")}
                schema={periods}
                defaults={{
                  visitor_months: String(open.periods.visitor_months),
                  incident_months: String(open.periods.incident_months),
                  maintenance_months: String(open.periods.maintenance_months),
                  account_months: String(open.periods.account_months),
                }}
                save={t("Save the periods")}
                onClose={close}
                onSave={async (body) => {
                  await call(api.PUT("/societies/{societyId}/retention", { params, body }));
                  await finish(t("The periods were saved."));
                }}
              >
                {(form) => (
                  <>
                    <p>{t("In months: 12 is one year, 96 is eight years.")}</p>
                    {kinds().map(([name, words]) => (
                      <Input key={name} form={form} name={name} label={words} inputMode="numeric" />
                    ))}
                  </>
                )}
              </FormDialog>
            )}
          </>
        )}
      </Loaded>
    </>
  );
}
