"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { Moment, Timeline } from "@/components/timeline";
import { ActionDialog, Done, FormDialog, TextArea } from "@/components/forms";
import {
  Badge,
  Button,
  FormError,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { atTime } from "@/features/gate/words";
import { api, call, errorMessage } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { Numbers } from "./safety";
import { alarmKinds, dial, messageStatus, placeOf, updateKinds } from "./words";

const noteForm = z.object({ note: text(1000) });

export function EmergencyDetails({ id }: { id: string }) {
  const { me, may } = useCurrent();
  const client = useQueryClient();
  const path = { params: { path: { emergencyId: id } } };
  const query = useQuery({
    queryKey: ["emergency", id],
    queryFn: async () => (await call(api.GET("/emergencies/{emergencyId}", path))).data,
    staleTime: 0,
    refetchInterval: (now) => (now.state.data?.closed_at ? false : 5_000),
  });
  const come = useMutation({
    mutationFn: () => call(api.POST("/emergencies/{emergencyId}/coming", path)),
    onSuccess: () => client.invalidateQueries(),
  });
  const { open, done, show, close, finish } = useDialogs<{ name: "note" | "mistake" | "end" }>();
  return (
    <Loaded query={query}>
      {(alarm) => {
        const saidMistake = alarm.updates.some((update) => update.kind === "mistake");
        const over = !!alarm.closed_at;
        const writes = !over && may("security.emergency.raise");
        return (
          <>
            <PageHeader
              title={alarmKinds[alarm.kind]}
              intro={t("{value}. {raised_by} raised the alarm, {value2}.", {
                value: placeOf(alarm),
                raised_by: alarm.raised_by,
                value2: atTime(alarm.raised_at),
              })}
            />
            <Done message={done} />
            <div className="space-y-8">
              <div role="status">
                {over ? (
                  <Notice>
                    <p className="font-semibold">
                      {t("This alarm has ended, {value}.", { value: atTime(alarm.closed_at!) })}
                    </p>
                    <p>{alarm.closing_note}</p>
                  </Notice>
                ) : alarm.coming_by ? (
                  <Notice tone="warning">
                    <p className="text-xl font-semibold">
                      {alarm.coming_by === me.user.display_name && alarm.coming
                        ? t("You are on the way.")
                        : t("{coming_by} is on the way.", { coming_by: alarm.coming_by })}
                    </p>
                    <p>{t("Since {value}", { value: atTime(alarm.coming_at!) })}</p>
                  </Notice>
                ) : (
                  <Notice tone="error">
                    <p className="text-xl font-semibold">{t("Nobody is on the way yet.")}</p>
                    <p>
                      {alarm.mine
                        ? t(
                            "The guards on duty and the supervisor have been told. This page shows when somebody comes.",
                          )
                        : t("The person waits to hear that somebody comes.")}
                    </p>
                  </Notice>
                )}
              </div>
              {!over && (
                <section className="space-y-3" aria-label={t("Numbers to call")}>
                  <Numbers numbers={alarm.numbers} />
                  <p className="text-sm text-muted-foreground">
                    {t("Nobody has called these numbers for you.")}
                  </p>
                </section>
              )}
              <FormError message={come.error ? errorMessage(come.error) : undefined} />
              {writes && (
                <div className="flex flex-wrap gap-3">
                  {alarm.can_answer && !alarm.coming && (
                    <Button
                      variant="primary"
                      className="min-h-14 text-lg"
                      busy={come.isPending}
                      onClick={() => come.mutate()}
                    >
                      {t("I am going there")}
                    </Button>
                  )}
                  <Button className="min-h-14 text-lg" onClick={() => show({ name: "note" })}>
                    {t("Write something")}
                  </Button>
                  {alarm.mine && !saidMistake && (
                    <Button className="min-h-14 text-lg" onClick={() => show({ name: "mistake" })}>
                      {t("It was a mistake")}
                    </Button>
                  )}
                  {alarm.can_answer && (
                    <Button className="min-h-14 text-lg" onClick={() => show({ name: "end" })}>
                      {t("End the alarm")}
                    </Button>
                  )}
                </div>
              )}
              {alarm.contacts && (
                <Section title={t("People to call about this")}>
                  <Panel>
                    {alarm.contacts.length === 0 ? (
                      <p className="px-4 py-3 text-muted-foreground">
                        {t("No emergency contact is recorded.")}
                      </p>
                    ) : (
                      <ul className="divide-y divide-border">
                        {alarm.contacts.map((contact) => (
                          <li key={contact.name + contact.phone} className="px-4 py-3">
                            <a href={dial(contact.phone)} className="link text-lg">
                              {contact.phone}
                            </a>
                            <p>
                              {contact.name}
                              <span className="text-muted-foreground">
                                {t("{relationship} (for {resident_name})", {
                                  relationship: contact.relationship && `, ${contact.relationship}`,
                                  resident_name: contact.resident_name,
                                })}
                              </span>
                            </p>
                          </li>
                        ))}
                      </ul>
                    )}
                  </Panel>
                </Section>
              )}
              {alarm.messages.length > 0 && (
                <Section title={t("Emergency contacts who agreed to an SMS")}>
                  <Panel>
                    <ul className="divide-y divide-border">
                      {alarm.messages.map((message, i) => (
                        <li key={i} className="flex flex-wrap items-center gap-x-3 px-4 py-3">
                          <span className="font-medium">{message.name}</span>
                          <Badge attention={message.status === "failed"}>
                            {messageStatus[message.status]}
                          </Badge>
                        </li>
                      ))}
                    </ul>
                  </Panel>
                </Section>
              )}
              <Section title={t("What happened")}>
                <Panel>
                  <Timeline>
                    {alarm.updates.map((update) => (
                      <Moment key={update.id}>
                        <p>
                          <span className="font-semibold">{update.by}</span>{" "}
                          {updateKinds[update.kind]}
                          <span className="text-muted-foreground">, {atTime(update.at)}</span>
                        </p>
                        {update.note && <p className="whitespace-pre-line">{update.note}</p>}
                      </Moment>
                    ))}
                  </Timeline>
                </Panel>
              </Section>
            </div>
            {open?.name === "note" && (
              <FormDialog
                title={t("Write something")}
                schema={noteForm}
                defaults={{ note: "" }}
                save={t("Send")}
                onClose={close}
                onSave={async (body) => {
                  await call(api.POST("/emergencies/{emergencyId}/notes", { ...path, body }));
                  await finish(t("Whoever follows this alarm can read it."));
                }}
              >
                {(form) => (
                  <TextArea
                    form={form}
                    name="note"
                    label={t("What the others should know")}
                    hint={t("Such as “The door is open” or “The ambulance has been called”.")}
                    rows={3}
                  />
                )}
              </FormDialog>
            )}
            {open?.name === "mistake" && (
              <ActionDialog
                title={t("Was it a mistake?")}
                confirm={t("It was a mistake")}
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/emergencies/{emergencyId}/mistake", path));
                  await finish(t("Thank you. A guard still looks in on you."));
                }}
              >
                <p>
                  {t(
                    "The guards see that you said so. One of them still looks whether everything is all right, and then ends the alarm.",
                  )}
                </p>
              </ActionDialog>
            )}
            {open?.name === "end" && (
              <FormDialog
                title={t("End the alarm")}
                schema={noteForm}
                defaults={{ note: "" }}
                save={t("End the alarm")}
                onClose={close}
                onSave={async (body) => {
                  await call(api.POST("/emergencies/{emergencyId}/close", { ...path, body }));
                  await finish(t("The alarm has ended."));
                }}
              >
                {(form) => (
                  <>
                    {saidMistake && (
                      <p>
                        {t(
                          "Speak to the person yourself, and alone if you can. Somebody may have made them say that it was a mistake.",
                        )}
                      </p>
                    )}
                    <TextArea
                      form={form}
                      name="note"
                      label={t("What you found and did")}
                      hint={t("The person who raised the alarm can read it.")}
                      rows={3}
                    />
                  </>
                )}
              </FormDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}
