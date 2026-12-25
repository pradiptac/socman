"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { Done, FormDialog, Input } from "@/components/forms";
import { Toggle } from "@/components/toggle";
import { Button, Facts, FormError, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { api, call, errorMessage, type MyRecord, type Sharing } from "@/lib/api/client";
import { optionalText } from "@/lib/forms";
import { formatDate } from "@/lib/format";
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
        title="Your details"
        intro={`What ${me.context.society_name} has on record about you.`}
      />
      <Done message={done} />
      <Loaded query={query}>
        {(record) => (
          <div className="space-y-10">
            <Panel className="space-y-4 p-6">
              <Facts
                items={[
                  ["Name", record.display_name],
                  ["Email", record.email ?? "Not recorded"],
                  ["Phone", record.phone ?? "Not recorded"],
                  [
                    "Identity",
                    record.identity_check
                      ? `Checked on ${formatDate(record.identity_check.checked_at)}: ${documents[record.identity_check.document_type].toLowerCase()}`
                      : "Not checked",
                  ],
                ]}
              />
              <p className="text-sm text-muted">
                Your name and email address are changed by the society’s office.
              </p>
              {may("resident.self.manage") && (
                <Button onClick={() => show({ name: "phone", record })}>
                  Change your phone number
                </Button>
              )}
            </Panel>
            <Section title="In an emergency">
              <p className="mb-3 max-w-prose text-muted">
                Whom the office may call if something happens to you. Tell these people that you
                name them here.
              </p>
              <EmergencyContacts residentId={record.id} />
            </Section>
            <NeighboursSee record={record} />
          </div>
        )}
      </Loaded>
      {open && (
        <FormDialog
          title="Change your phone number"
          schema={phoneForm}
          defaults={{ phone: open.record.phone ?? "" }}
          save="Save number"
          onClose={close}
          onSave={async (values) => {
            await call(
              api.PATCH("/me/resident", { body: { ...values, version: open.record.version } }),
            );
            await finish("Your phone number was saved.");
          }}
        >
          {(form) => (
            <Input
              form={form}
              name="phone"
              type="tel"
              autoComplete="tel"
              label="Phone"
              hint="Leave it empty to remove the number."
            />
          )}
        </FormDialog>
      )}
    </>
  );
}

function NeighboursSee({ record }: { record: MyRecord }) {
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
    <Section title="What neighbours see">
      <div className="space-y-3">
        <FormError message={save.error ? errorMessage(save.error) : undefined} />
        <Panel className="divide-y divide-line">
          <Toggle
            label="List me among the neighbours"
            hint="Other residents then see your name and unit. The office sees your details either way."
            checked={now.listed}
            disabled={locked}
            onChange={(listed) =>
              save.mutate(listed ? { ...now, listed } : { listed, phone: false, email: false })
            }
          />
          <Toggle
            label="Show my phone number"
            checked={now.phone}
            disabled={locked || !now.listed}
            onChange={(phone) => save.mutate({ ...now, phone })}
          />
          <Toggle
            label="Show my email address"
            checked={now.email}
            disabled={locked || !now.listed}
            onChange={(email) => save.mutate({ ...now, email })}
          />
        </Panel>
        <p role="status" className="text-muted">
          {save.isSuccess && "Saved."}
        </p>
      </div>
    </Section>
  );
}
