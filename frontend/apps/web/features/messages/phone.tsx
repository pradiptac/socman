"use client";

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, FormDialog, Input, Select } from "@/components/forms";
import { Button, Loaded, Panel, Section } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { channels } from "./words";

const newNumber = z.object({ channel: z.enum(["sms", "whatsapp"]), number: text(20) });
const newCode = z.object({ code: text(10) });

/** Urgent messages by SMS or WhatsApp. They cost money, so there are few, and only for those who agreed. */
export function PhoneMessages() {
  const { me, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: "number" | "code" | "stop" }>();
  const [asked, setAsked] = useState(false);
  const query = useQuery({
    queryKey: ["message-phone", societyId],
    queryFn: async () => (await call(api.GET("/message-phone"))).data,
  });
  if (query.data && query.data.offered.length === 0 && !query.data.channel) return null;
  const locked = me.context.read_only;
  return (
    <Section title="Urgent messages to your phone">
      <Loaded query={query}>
        {({ offered, channel, ending, agreed_at }) => (
          <Panel className="flex flex-col gap-3 px-4 py-3">
            {!channel && (
              <p>
                {me.context.society_name} can reach you by{" "}
                {offered.map((name) => channels[name]).join(" or ")} when something cannot wait: a
                visitor at the gate, an emergency, or a bill that is 30 days late. Nothing else.
              </p>
            )}
            {channel && agreed_at && (
              <p>
                <span className="block font-medium">
                  {channels[channel]} to the number that ends in {ending}
                </span>
                <span className="block text-sm text-muted-foreground">
                  You agreed on {formatDate(agreed_at)}. Only visitors at the gate, emergencies and
                  bills that are 30 days late.
                </span>
                {!offered.includes(channel) && (
                  <span className="mt-1 block">
                    {me.context.society_name} does not send {channels[channel]} at the moment.
                  </span>
                )}
              </p>
            )}
            {channel && !agreed_at && (
              <p>
                <span className="block font-medium">
                  We sent a code by {channels[channel]} to the number that ends in {ending}
                </span>
                <span className="block text-sm text-muted-foreground">
                  It works for 15 minutes. Enter it to show that the number is yours.
                </span>
              </p>
            )}
            <div className="flex flex-wrap gap-3">
              {channel && !agreed_at && (
                <Button variant="primary" disabled={locked} onClick={() => show({ name: "code" })}>
                  Enter the code
                </Button>
              )}
              {offered.length > 0 && (
                <Button disabled={locked} onClick={() => show({ name: "number" })}>
                  {channel ? "Use another number" : "Give a number"}
                </Button>
              )}
              {channel && (
                <Button disabled={locked} onClick={() => show({ name: "stop" })}>
                  {agreed_at ? "Stop these messages" : "Remove the number"}
                </Button>
              )}
            </div>
            <p role="status" className="text-muted-foreground empty:hidden">
              {done}
            </p>
            {open?.name === "number" && (
              <FormDialog
                title="Urgent messages to your phone"
                schema={newNumber}
                defaults={{ channel: offered[0]!, number: "" }}
                save="Send me a code"
                onClose={close}
                onSave={async (body) => {
                  await call(api.PUT("/message-phone", { body }));
                  setAsked(true);
                  await finish("", { name: "code" });
                }}
              >
                {(form) => (
                  <>
                    <Select
                      form={form}
                      name="channel"
                      label="By"
                      options={offered.map((name) => [name, channels[name]])}
                    />
                    <Input
                      form={form}
                      name="number"
                      type="tel"
                      autoComplete="tel"
                      label="Your number"
                      hint="With the country code, such as +91 98765 43210."
                    />
                    <p className="text-sm text-muted-foreground">
                      By entering the code you agree that {me.context.society_name} sends urgent
                      messages to this number. You can stop them here at any time.
                    </p>
                  </>
                )}
              </FormDialog>
            )}
            {open?.name === "code" && (
              <FormDialog
                title="Enter the code"
                schema={newCode}
                defaults={{ code: "" }}
                save="Agree to urgent messages"
                onClose={close}
                onSave={async (body) => {
                  await call(api.POST("/message-phone/confirm", { body }));
                  await finish("Urgent messages now also come to your phone.");
                }}
              >
                {(form) => (
                  <>
                    {asked && <p>A code is on its way. It can take a minute.</p>}
                    <Input
                      form={form}
                      name="code"
                      label="Code"
                      inputMode="numeric"
                      autoComplete="one-time-code"
                    />
                  </>
                )}
              </FormDialog>
            )}
            {open?.name === "stop" && (
              <ActionDialog
                title={agreed_at ? "Stop these messages?" : "Remove this number?"}
                confirm={agreed_at ? "Stop them" : "Remove it"}
                onClose={close}
                onSave={async () => {
                  await call(api.DELETE("/message-phone"));
                  await finish("Your number was removed.");
                }}
              >
                <p>
                  We delete the number. Urgent messages still show in the app and come by email.
                </p>
              </ActionDialog>
            )}
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}
