"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { Done, FormDialog, Input } from "@/components/forms";
import { Toggle } from "@/components/toggle";
import { Button, Facts, FormError, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { api, call, errorMessage, type MyRecord, type Sharing } from "@/lib/api/client";
import { optionalText } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { EmergencyContacts } from "./emergency-contacts";
import { useMyRecord } from "./use-my-record";
import { documents } from "./words";

const phoneForm = z.object({ phone: optionalText(30) });

export function MyDetails() {
  const { me, may } = useCurrent();
  const query = useMyRecord();
  const { open, done, show, close, finish } = useDialogs<{ name: "phone"; record: MyRecord }>();
  return (
    <>
      <PageHeader
        title={t("Your details")}
        intro={t("What {society_name} has on record about you.", {
          society_name: me.context.society_name,
        })}
      />
      <Done message={done} />
      <Loaded query={query}>
        {(record) => (
          <div className="space-y-10">
            <Panel className="space-y-4 p-6">
              <Facts
                items={[
                  [t("Name"), record.display_name],
                  [t("Email"), record.email ?? t("Not recorded")],
                  [t("Phone"), record.phone ?? t("Not recorded")],
                  [
                    t("Identity"),
                    record.identity_check
                      ? t("Checked on {checked_at}: {value}", {
                          checked_at: formatDate(record.identity_check.checked_at),
                          value: documents[record.identity_check.document_type].toLowerCase(),
                        })
                      : t("Not checked"),
                  ],
                ]}
              />
              <p className="text-sm text-muted-foreground">
                {t("Your name and email address are changed by the society’s office.")}
              </p>
              {may("resident.self.manage") && (
                <Button onClick={() => show({ name: "phone", record })}>
                  {t("Change your phone number")}
                </Button>
              )}
            </Panel>
            <Section title={t("In an emergency")}>
              <p className="mb-3 max-w-prose text-muted-foreground">
                {t(
                  "Whom the office may call if something happens to you. Tell these people that you name them here.",
                )}
              </p>
              <EmergencyContacts residentId={record.id} />
            </Section>
            <Choices record={record} />
          </div>
        )}
      </Loaded>
      {open && (
        <FormDialog
          title={t("Change your phone number")}
          schema={phoneForm}
          defaults={{ phone: open.record.phone ?? "" }}
          save={t("Save number")}
          onClose={close}
          onSave={async (values) => {
            await call(
              api.PATCH("/me/resident", { body: { ...values, version: open.record.version } }),
            );
            await finish(t("Your phone number was saved."));
          }}
        >
          {(form) => (
            <Input
              form={form}
              name="phone"
              type="tel"
              autoComplete="tel"
              label={t("Phone")}
              hint={t("Leave it empty to remove the number.")}
            />
          )}
        </FormDialog>
      )}
    </>
  );
}

function Choices({ record }: { record: MyRecord }) {
  const { may, societyId } = useCurrent();
  const client = useQueryClient();
  const save = useMutation({
    scope: { id: "sharing" }, // Quick changes are sent one after the other, in order.
    mutationFn: (body: Sharing) => call(api.PUT("/me/resident/sharing", { body })),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ["directory", societyId] });
      return client.invalidateQueries({ queryKey: ["my-record", societyId] });
    },
  });
  const now = save.isPending ? save.variables : record.sharing;
  const locked = !may("resident.self.manage");
  return (
    <>
      <Section title={t("At the gate")}>
        <Panel>
          <Toggle
            label={t("The gate may phone me when someone is waiting")}
            hint={
              record.phone
                ? t(
                    "The guard gets your number for one call, and only while a visitor waits for your answer.",
                  )
                : t("Add your phone number first.")
            }
            checked={now.gate_calls}
            disabled={locked || (!record.phone && !now.gate_calls)}
            onChange={(gate_calls) => save.mutate({ ...now, gate_calls })}
          />
        </Panel>
      </Section>
      <Section title={t("What neighbours see")}>
        <Panel className="divide-y divide-border">
          <Toggle
            label={t("List me among the neighbours")}
            hint={t(
              "Other residents then see your name and unit. The office sees your details either way.",
            )}
            checked={now.listed}
            disabled={locked}
            onChange={(listed) =>
              save.mutate(
                listed ? { ...now, listed } : { ...now, listed, phone: false, email: false },
              )
            }
          />
          <Toggle
            label={t("Show my phone number")}
            checked={now.phone}
            disabled={locked || !now.listed}
            onChange={(phone) => save.mutate({ ...now, phone })}
          />
          <Toggle
            label={t("Show my email address")}
            checked={now.email}
            disabled={locked || !now.listed}
            onChange={(email) => save.mutate({ ...now, email })}
          />
        </Panel>
        <div className="mt-3">
          <FormError message={save.error ? errorMessage(save.error) : undefined} />
          <p role="status" className="text-muted-foreground">
            {save.isSuccess && t("Saved.")}
          </p>
        </div>
      </Section>
    </>
  );
}
