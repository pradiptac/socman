"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useForm } from "react-hook-form";
import type { z } from "zod";

import { ActionDialog, Done, TextArea, type Form } from "@/components/forms";
import { Button, FormError, Loaded, PageHeader, Panel } from "@/components/ui";
import { cn } from "@/lib/cn";
import { BlockDialog, ReportPost } from "@/features/house-rules/block";
import { RulesBefore } from "@/features/house-rules/rules";
import { api, call, type AdvertTalk } from "@/lib/api/client";
import { showErrors } from "@/lib/forms";
import { formatDateTime } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";

import { messageForm } from "./advert";
import { MarketTabs } from "./tabs";

/** What two neighbours write to each other about an advert. */
export function Talk({ id }: { id: string }) {
  const path = { params: { path: { advertTalkId: id } } };
  const query = useQuery({
    queryKey: ["advert-talk", id],
    queryFn: async () => (await call(api.GET("/advert-talks/{advertTalkId}", path))).data,
    // Somebody may be answering just now.
    refetchInterval: 15_000,
  });
  const { open, done, show, close, finish } = useDialogs<{ name: "stop" | "block" | "report" }>();
  return (
    <>
      <MarketTabs />
      <Loaded query={query}>
        {(talk) => (
          <>
            <PageHeader
              title={talk.with_name}
              intro={
                talk.advert_shown ? (
                  <Link href={`/adverts/${talk.advert_id}`} className="link">
                    {talk.title}
                  </Link>
                ) : (
                  talk.title
                )
              }
              action={
                <div className="flex flex-wrap gap-3">
                  {!talk.reported && (
                    <Button variant="quiet" onClick={() => show({ name: "report" })}>
                      {t("Report it to the office")}
                    </Button>
                  )}
                  {!talk.blocked && (
                    <Button variant="quiet" onClick={() => show({ name: "block" })}>
                      {t("Block {name}", { name: talk.with_name })}
                    </Button>
                  )}
                  {!talk.stopped && (
                    <Button onClick={() => show({ name: "stop" })}>
                      {t("Stop the conversation")}
                    </Button>
                  )}
                </div>
              }
            />
            <Done message={done} />
            <Panel className="max-w-3xl space-y-6 p-4 sm:p-6">
              <Messages talk={talk} />
              {talk.reported && (
                <p className="text-muted-foreground">
                  {t("You showed this conversation to the office. It decides about it.")}
                </p>
              )}
              {talk.blocked ? (
                <p className="text-muted-foreground">
                  {tx(
                    "You blocked {name}. You can undo it with the <1>house rules</1>.",
                    { name: talk.with_name },
                    {
                      1: (inner) => (
                        <Link href="/house-rules" className="link">
                          {inner}
                        </Link>
                      ),
                    },
                  )}
                </p>
              ) : talk.stopped ? (
                <p className="text-muted-foreground">
                  {t("This conversation was stopped. Nobody can write in it any more.")}
                </p>
              ) : talk.can_write ? (
                <RulesBefore>
                  <Write id={id} />
                </RulesBefore>
              ) : (
                <p className="text-muted-foreground">{t("Nobody can write here now.")}</p>
              )}
            </Panel>
            {open?.name === "block" && (
              <BlockDialog
                name={talk.with_name}
                of={{ talk_id: id }}
                onClose={close}
                onDone={() => finish(t("{name} is blocked.", { name: talk.with_name }))}
              />
            )}
            {open?.name === "report" && (
              <ReportPost
                of={{ talk_id: id }}
                onClose={close}
                onDone={() => finish(t("The conversation was reported."))}
              >
                <p>
                  {t(
                    "The office can then read what the two of you wrote until now. {name} is not told that it was you.",
                    { name: talk.with_name },
                  )}
                </p>
              </ReportPost>
            )}
            {open?.name === "stop" && (
              <ActionDialog
                title={t("Stop the conversation?")}
                confirm={t("Stop the conversation")}
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/advert-talks/{advertTalkId}/stop", path));
                  await finish(t("The conversation was stopped."));
                }}
              >
                <p>
                  {t("Neither of you can write in it any more. {name} sees that it was stopped.", {
                    name: talk.with_name,
                  })}
                </p>
              </ActionDialog>
            )}
          </>
        )}
      </Loaded>
    </>
  );
}

function Messages({ talk }: { talk: AdvertTalk }) {
  return (
    <ol className="space-y-3" aria-live="polite">
      {talk.messages.map((message) => (
        <li key={message.id} className={cn("flex", message.mine && "justify-end")}>
          <div
            className={cn(
              "max-w-[85%] rounded-xl px-4 py-2.5",
              message.mine ? "bg-primary-soft" : "bg-muted",
            )}
          >
            <p className="text-sm text-muted-foreground">
              {message.mine ? t("You") : talk.with_name}, {formatDateTime(message.created_at)}
            </p>
            <p className="break-words whitespace-pre-line">{message.words}</p>
          </div>
        </li>
      ))}
    </ol>
  );
}

type Values = z.output<typeof messageForm>;

function Write({ id }: { id: string }) {
  const client = useQueryClient();
  const form = useForm<Values>({
    resolver: zodResolver(messageForm),
    defaultValues: { words: "" },
  });
  const { errors, isSubmitting } = form.formState;
  const submit = form.handleSubmit(async (body) => {
    try {
      await call(
        api.POST("/advert-talks/{advertTalkId}/messages", {
          params: { path: { advertTalkId: id } },
          body,
        }),
      );
      form.reset();
      await client.invalidateQueries({ queryKey: ["advert-talk", id] });
    } catch (error) {
      showErrors(error, form.setError, ["words"]);
    }
  });
  return (
    <form noValidate onSubmit={submit} className="space-y-3 border-t border-border pt-4">
      <FormError message={errors.root?.message} />
      <TextArea
        form={form as unknown as Form<Values>}
        name="words"
        label={t("Your message")}
        hint={t("Only the two of you can read it.")}
        rows={3}
      />
      <Button type="submit" variant="primary" busy={isSubmitting}>
        {t("Send")}
      </Button>
    </form>
  );
}
