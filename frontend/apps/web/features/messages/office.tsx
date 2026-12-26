"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, TextArea } from "@/components/forms";
import { Toggle } from "@/components/toggle";
import {
  Badge,
  Button,
  Empty,
  FormError,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import {
  api,
  call,
  errorMessage,
  type FailedDelivery,
  type MessageTemplate,
} from "@/lib/api/client";
import { optionalText, text } from "@/lib/forms";
import { formatDate, formatDateTime } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { Deliveries } from "./deliveries";
import { MessageTabs } from "./frame";
import { channels, example, occasions, places, reasons, topics } from "./words";

/** What went out in the last 30 days, and what did not arrive. */
export function Delivery() {
  const { me, may, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{
    name: "retry";
    one?: FailedDelivery;
  }>();
  const params = { path: { societyId } };
  const sent = useQuery({
    queryKey: ["deliveries", societyId],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/deliveries", { params }))).data.channels,
  });
  const failed = usePages(["deliveries", societyId, "failed"], (cursor) =>
    call(
      api.GET("/societies/{societyId}/deliveries/failed", {
        params: { ...params, query: { cursor } },
      }),
    ),
  );
  const mayRetry = may("communications.message.manage");
  return (
    <>
      <MessageTabs />
      <PageHeader
        title="Delivery"
        intro={`What ${me.context.society_name} sent outside of the app in the last 30 days. In the app every message is there, whatever happened to these.`}
      />
      <Done message={done} />
      <div className="space-y-8">
        <Loaded query={sent}>
          {(rows) =>
            rows.length === 0 ? (
              <Panel>
                <Empty>Nothing was sent in the last 30 days.</Empty>
              </Panel>
            ) : (
              <Deliveries channels={rows} />
            )
          }
        </Loaded>
        <Section
          title="Not delivered"
          action={
            mayRetry &&
            !!failed.data?.length && (
              <Button onClick={() => show({ name: "retry" })}>Send all of them again</Button>
            )
          }
        >
          <Loaded query={failed}>
            {(rows) => (
              <Panel>
                {rows.length === 0 ? (
                  <Empty>Everything arrived.</Empty>
                ) : (
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">Who</th>
                        <th scope="col">Sent by</th>
                        <th scope="col">About</th>
                        <th scope="col">What went wrong</th>
                        <th scope="col">
                          <span className="sr-only">Send again</span>
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {rows.map((row) => (
                        <tr key={row.id}>
                          <td>
                            <span className="font-medium">{row.person}</span>
                            <span className="block text-sm text-muted-foreground">
                              {formatDateTime(row.failed_at)}
                            </span>
                          </td>
                          <td data-label="Sent by">{channels[row.channel]}</td>
                          <td data-label="About">{topics[row.topic]}</td>
                          <td data-label="What went wrong">{reasons[row.reason]}</td>
                          <td className="sm:text-right">
                            {mayRetry && (
                              <Button
                                variant="quiet"
                                onClick={() => show({ name: "retry", one: row })}
                              >
                                Send again
                                <span className="sr-only"> to {row.person}</span>
                              </Button>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
                <LoadMore query={failed} words="Show earlier ones" />
              </Panel>
            )}
          </Loaded>
        </Section>
      </div>
      {open && (
        <ActionDialog
          title={open.one ? "Send this message again?" : "Send all of them again?"}
          confirm="Send again"
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/societies/{societyId}/deliveries/retry", {
                params,
                body: { delivery_id: open.one?.id ?? null },
              }),
            );
            await finish(
              open.one
                ? "The message is on its way again."
                : "The messages are on their way again.",
            );
          }}
        >
          <p>
            {open.one
              ? `${open.one.person} gets it by ${channels[open.one.channel]}, if it works this time.`
              : "Each person gets only what did not arrive before."}
          </p>
        </ActionDialog>
      )}
    </>
  );
}

const wording = z.object({
  title: text(160).refine((value) => !/[\r\n]/.test(value), "Write this in one line."),
  body: optionalText(2000),
});

/** The society's own words for some messages. */
export function Wording() {
  const { may, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{
    name: "edit" | "clear";
    template: MessageTemplate;
  }>();
  const params = { path: { societyId } };
  const query = useQuery({
    queryKey: ["message-templates", societyId],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/message-templates", { params }))).data.items,
  });
  return (
    <>
      <MessageTabs />
      <PageHeader
        title="Wording"
        intro="Say it in your own words. Messages about sign-in and security always read the same, so that people recognise them."
      />
      <Done message={done} />
      <Loaded query={query}>
        {(templates) => (
          <Panel>
            <ul className="divide-y divide-border">
              {templates.map((template) => (
                <li key={template.kind} className="space-y-1 px-4 py-4">
                  <div className="flex flex-wrap items-center justify-between gap-x-6">
                    <h2 className="text-base">
                      {occasions[template.kind]}{" "}
                      {template.updated_at && <Badge>Your own words</Badge>}
                    </h2>
                    {may("communications.message.manage") && (
                      <span className="flex gap-4">
                        {template.updated_at && (
                          <Button variant="quiet" onClick={() => show({ name: "clear", template })}>
                            Use the usual words
                            <span className="sr-only"> for {occasions[template.kind]}</span>
                          </Button>
                        )}
                        <Button variant="quiet" onClick={() => show({ name: "edit", template })}>
                          Change
                          <span className="sr-only"> {occasions[template.kind]}</span>
                        </Button>
                      </span>
                    )}
                  </div>
                  <p>{example(template.title, template.kind)}</p>
                  {template.body && (
                    <p className="max-w-prose whitespace-pre-line text-muted-foreground">
                      {example(template.body, template.kind)}
                    </p>
                  )}
                  {template.updated_at && (
                    <p className="text-sm text-muted-foreground">
                      Changed {template.updated_by && `by ${template.updated_by} `}on{" "}
                      {formatDate(template.updated_at)}
                    </p>
                  )}
                </li>
              ))}
            </ul>
          </Panel>
        )}
      </Loaded>
      {open?.name === "edit" && (
        <FormDialog
          title={occasions[open.template.kind]}
          schema={wording}
          defaults={{ title: open.template.title, body: open.template.body ?? "" }}
          save="Save these words"
          onClose={close}
          onSave={async (body) => {
            await call(
              api.PUT("/societies/{societyId}/message-templates/{kind}", {
                params: { path: { societyId, kind: open.template.kind } },
                body,
              }),
            );
            await finish("The next messages use these words.");
          }}
        >
          {(form) => (
            <>
              <Input
                form={form}
                name="title"
                label="Message"
                hint="It shows in the app, as the subject of the email, and in an SMS."
              />
              <TextArea
                form={form}
                name="body"
                label="More words in the email (optional)"
                hint="Emails can be read by others on the way, so leave out amounts and names."
                rows={4}
              />
              <div className="rounded-md bg-muted px-3 py-2 text-sm">
                <p>You can write these in, and we fill them in for each person:</p>
                <ul>
                  {open.template.places.map((place) => (
                    <li key={place}>
                      <strong>{`{${place}}`}</strong> for {places[place]}
                    </li>
                  ))}
                </ul>
              </div>
              <div role="status">
                <p className="text-sm text-muted-foreground">It will read like this:</p>
                <p className="font-medium break-words">
                  {example(form.watch("title"), open.template.kind)}
                </p>
              </div>
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "clear" && (
        <ActionDialog
          title="Use the usual words again?"
          confirm="Use the usual words"
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/societies/{societyId}/message-templates/{kind}", {
                params: { path: { societyId, kind: open.template.kind } },
              }),
            );
            await finish("The next messages use the usual words.");
          }}
        >
          <p>Your own words are removed. The message then reads:</p>
          <p className="font-medium">{example(open.template.usual_title, open.template.kind)}</p>
        </ActionDialog>
      )}
    </>
  );
}

/** Whether the society sends SMS and WhatsApp messages at all. */
export function MessageChannels() {
  const { me, may, societyId } = useCurrent();
  const client = useQueryClient();
  const params = { path: { societyId } };
  const key = ["message-channels", societyId];
  const query = useQuery({
    queryKey: key,
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/message-channels", { params }))).data,
  });
  const save = useMutation({
    scope: { id: "message-channels" },
    mutationFn: (body: { sms: boolean; whatsapp: boolean }) =>
      call(api.PUT("/societies/{societyId}/message-channels", { params, body })),
    onSuccess: () => client.invalidateQueries({ queryKey: key }),
  });
  const agreed = (people: number) =>
    people === 0
      ? "Nobody has agreed to them yet."
      : people === 1
        ? "1 person agreed to them."
        : `${people} people agreed to them.`;
  return (
    <>
      <MessageTabs />
      <PageHeader
        title="SMS and WhatsApp"
        intro="Only for what cannot wait: a visitor at the gate, an emergency, or a bill that is 30 days late. Only those who agreed get them, and each of these messages may cost money."
      />
      <Loaded query={query}>
        {(now) => (
          <div className="space-y-4">
            <FormError message={save.error ? errorMessage(save.error) : undefined} />
            {!now.sms.connected && !now.whatsapp.connected && (
              <Notice>
                No company that sends these messages is connected yet. Until then, urgent messages
                come in the app, by email and on devices.
              </Notice>
            )}
            <Panel className="max-w-2xl divide-y divide-border">
              {(["sms", "whatsapp"] as const).map((name) => (
                <Toggle
                  key={name}
                  label={`Send ${channels[name]} messages`}
                  hint={
                    now[name].connected ? agreed(now[name].people) : "Not connected at the moment."
                  }
                  checked={(save.isPending ? save.variables[name] : undefined) ?? now[name].on}
                  disabled={
                    me.context.read_only ||
                    !may("communications.channel.manage") ||
                    (!now[name].connected && !now[name].on)
                  }
                  onChange={(next) =>
                    save.mutate({ sms: now.sms.on, whatsapp: now.whatsapp.on, [name]: next })
                  }
                />
              ))}
            </Panel>
            <p role="status" className="text-muted-foreground">
              {save.isSuccess && "Saved."}
            </p>
          </div>
        )}
      </Loaded>
    </>
  );
}
