"use client";

import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Tick } from "@/components/forms";
import { Button, Empty, Loaded, Panel } from "@/components/ui";
import { api, call, type EmergencyContact } from "@/lib/api/client";
import { optionalText, text } from "@/lib/forms";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

const most = 5;
const contactForm = z.object({
  name: text(120),
  relationship: optionalText(60),
  phone: text(30),
  tell_by_sms: z.boolean(),
});

/** Reading them as the office leaves a trace, so mount this only when someone asks for them. */
export function EmergencyContacts({ residentId }: { residentId: string }) {
  const { may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<
    { name: "add" } | { name: "edit" | "remove"; contact: EmergencyContact }
  >();
  const query = useQuery({
    queryKey: ["emergency-contacts", residentId],
    queryFn: async () =>
      (
        await call(
          api.GET("/residents/{residentId}/emergency-contacts", {
            params: { path: { residentId } },
          }),
        )
      ).data,
    // Coming back to the tab is not another look.
    staleTime: Infinity,
  });
  const mayManage = may("resident.emergency_contact.manage");
  const editing = open?.name === "edit" ? open.contact : undefined;
  return (
    <>
      <Done message={done} />
      <Loaded query={query}>
        {(contacts) => (
          <Panel>
            {contacts.length === 0 ? (
              <Empty>{t("Nobody is recorded.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {contacts.map((contact) => (
                  <li
                    key={contact.id}
                    className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-2"
                  >
                    <p>
                      <span className="font-medium">{contact.name}</span>
                      {contact.relationship && (
                        <span className="text-muted-foreground">, {contact.relationship}</span>
                      )}
                      <a href={`tel:${contact.phone.replace(/\s/g, "")}`} className="link block">
                        {contact.phone}
                      </a>
                      {contact.tell_by_sms && (
                        <span className="block text-sm text-muted-foreground">
                          {t("Gets an SMS when an alarm is raised")}
                        </span>
                      )}
                    </p>
                    {mayManage && (
                      <div className="flex gap-x-4">
                        <Button variant="quiet" onClick={() => show({ name: "edit", contact })}>
                          {t("Edit")}
                          <span className="sr-only"> {contact.name}</span>
                        </Button>
                        <Button variant="quiet" onClick={() => show({ name: "remove", contact })}>
                          {t("Remove")}
                          <span className="sr-only"> {contact.name}</span>
                        </Button>
                      </div>
                    )}
                  </li>
                ))}
              </ul>
            )}
            {mayManage && contacts.length < most && (
              <div className="border-t border-border px-3">
                <Button variant="quiet" onClick={() => show({ name: "add" })}>
                  {t("Add an emergency contact")}
                </Button>
              </div>
            )}
          </Panel>
        )}
      </Loaded>
      {(open?.name === "add" || editing) && (
        <FormDialog
          title={editing ? t("Edit {name}", { name: editing.name }) : t("Add an emergency contact")}
          schema={contactForm}
          defaults={{
            name: editing?.name ?? "",
            relationship: editing?.relationship ?? "",
            phone: editing?.phone ?? "",
            tell_by_sms: editing?.tell_by_sms ?? false,
          }}
          save={editing ? t("Save changes") : t("Add contact")}
          onClose={close}
          onSave={async (values) => {
            if (editing) {
              await call(
                api.PATCH("/emergency-contacts/{emergencyContactId}", {
                  params: { path: { emergencyContactId: editing.id } },
                  body: { ...values, version: editing.version },
                }),
              );
            } else {
              await call(
                api.POST("/residents/{residentId}/emergency-contacts", {
                  params: { path: { residentId } },
                  body: values,
                }),
              );
            }
            await finish(
              editing ? t("Changes saved.") : t("{name} was added.", { name: values.name }),
            );
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="name" label={t("Name")} />
              <Input form={form} name="phone" type="tel" label={t("Phone")} />
              <Input
                form={form}
                name="relationship"
                label={t("Relationship (optional)")}
                hint={t("Such as sister or doctor.")}
              />
              <Tick
                form={form}
                name="tell_by_sms"
                label={t("Send them an SMS when this resident raises an alarm")}
                hint={t(
                  "Ask them first. Enter the number with the country code. It works once the society has turned SMS on.",
                )}
              />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "remove" && (
        <ActionDialog
          title={t("Remove {name}?", { name: open.contact.name })}
          confirm={t("Remove contact")}
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/emergency-contacts/{emergencyContactId}", {
                params: { path: { emergencyContactId: open.contact.id } },
              }),
            );
            await finish(t("{name} was removed.", { name: open.contact.name }));
          }}
        >
          <p>{t("Their name and phone number are deleted.")}</p>
        </ActionDialog>
      )}
    </>
  );
}
