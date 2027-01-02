"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, TextArea } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Facts,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { api, call, type ReportedPostItem } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { formatDateTime } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { useReportedPosts } from "./data";
import { MarketTabs } from "./tabs";
import { reportReasons } from "./words";

const kinds: Record<ReportedPostItem["kind"], string> = {
  get conversation() {
    return t("Conversation about");
  },
  get notice() {
    return t("Group notice");
  },
};

function Rows({ rows }: { rows: ReportedPostItem[] }) {
  return (
    <ul className="divide-y divide-border">
      {rows.map((post) => (
        <li key={post.id} className="px-4 py-3">
          <p className="flex flex-wrap items-center gap-2">
            <Link href={`/reported-posts/${post.id}`} className="link">
              {kinds[post.kind]}: {post.title}
            </Link>
            {post.removed !== null && (
              <Badge>{post.removed ? t("Removed") : t("Nothing was wrong")}</Badge>
            )}
          </p>
          <p>
            {t("By {about}. {reason}.", { about: post.about, reason: reportReasons[post.reason] })}
          </p>
          <p className="text-sm text-muted-foreground">
            {t("Reported by {reporter}, {created_at}", {
              reporter: post.reporter,
              created_at: formatDateTime(post.created_at),
            })}
          </p>
        </li>
      ))}
    </ul>
  );
}

/** What people wrote to each other or to a group, and somebody showed to the office. */
export function ReportedPosts() {
  const waiting = useReportedPosts("open");
  const [seesDecided, setSeesDecided] = useState(false);
  return (
    <>
      <MarketTabs />
      <PageHeader
        title={t("Reported messages")}
        intro={t(
          "Conversations and group notices that somebody showed to you. Nobody decides about their own.",
        )}
      />
      <div className="space-y-10">
        <Loaded query={waiting}>
          {(rows) => (
            <Panel>
              {rows.length === 0 ? (
                <Empty>{t("Nothing waits for you.")}</Empty>
              ) : (
                <Rows rows={rows} />
              )}
              <LoadMore query={waiting} />
            </Panel>
          )}
        </Loaded>
        <Section
          title={t("Decided")}
          action={
            !seesDecided && (
              <Button onClick={() => setSeesDecided(true)}>{t("Show what was decided")}</Button>
            )
          }
        >
          {seesDecided && <Decided />}
        </Section>
      </div>
    </>
  );
}

function Decided() {
  const decided = useReportedPosts("decided");
  return (
    <Loaded query={decided}>
      {(rows) => (
        <Panel>
          {rows.length === 0 ? (
            <Empty>{t("Nothing was decided yet.")}</Empty>
          ) : (
            <Rows rows={rows} />
          )}
          <LoadMore query={decided} />
        </Panel>
      )}
    </Loaded>
  );
}

const forms = { remove: z.object({ reason: text(500) }), keep: z.object({ reason: z.string() }) };

export function ReportedPost({ id }: { id: string }) {
  const { may } = useCurrent();
  const params = { path: { reportedPostId: id } };
  const query = useQuery({
    queryKey: ["reported-post", id],
    queryFn: async () => (await call(api.GET("/reported-posts/{reportedPostId}", { params }))).data,
  });
  const { open, done, show, close, finish } = useDialogs<{ name: "remove" | "keep" }>();
  const decide = (remove: boolean, message: string) => async (body: { reason: string }) => {
    await call(
      api.POST("/reported-posts/{reportedPostId}/decide", { params, body: { remove, ...body } }),
    );
    await finish(message);
  };
  return (
    <>
      <MarketTabs />
      <Loaded query={query}>
        {(post) => {
          const talk = post.kind === "conversation";
          return (
            <>
              <PageHeader
                title={post.title}
                intro={
                  talk
                    ? t("Conversation about an advert")
                    : t("Notice to the group {group_name}", { group_name: post.group_name })
                }
                action={
                  post.removed === null &&
                  may("community.advert.moderate") && (
                    <div className="flex flex-wrap gap-3">
                      <Button onClick={() => show({ name: "keep" })}>
                        {t("Nothing is wrong")}
                      </Button>
                      <Button variant="danger" onClick={() => show({ name: "remove" })}>
                        {talk ? t("Stop the conversation") : t("Remove the notice")}
                      </Button>
                    </div>
                  )
                }
              />
              <Done message={done} />
              <div className="max-w-3xl space-y-8">
                {post.removed !== null && post.decided_at && (
                  <Notice>
                    {t("{decided_by} decided on {decided_at}: {value}.", {
                      decided_by: post.decided_by,
                      decided_at: formatDateTime(post.decided_at),
                      value: post.removed ? t("removed") : t("nothing was wrong"),
                    })}
                  </Notice>
                )}
                <Panel className="space-y-4 p-4 sm:p-6">
                  <Facts
                    items={[
                      [t("Reported by"), post.reporter],
                      [t("It is about"), post.about],
                      [t("Reason"), reportReasons[post.reason]],
                      [t("Reported on"), formatDateTime(post.created_at)],
                    ]}
                  />
                  {post.words && <Prose>{post.words}</Prose>}
                </Panel>
                <Section title={talk ? t("What they wrote until then") : t("The notice")}>
                  <Panel className="p-4 sm:p-6">
                    {talk ? (
                      <ol className="space-y-4">
                        {post.messages.map((message) => (
                          <li key={message.id}>
                            <p className="text-sm text-muted-foreground">
                              {message.name}, {formatDateTime(message.created_at)}
                            </p>
                            <p className="break-words whitespace-pre-line">{message.words}</p>
                          </li>
                        ))}
                      </ol>
                    ) : (
                      <Prose>{post.body}</Prose>
                    )}
                  </Panel>
                </Section>
              </div>
              {open && (
                <FormDialog
                  title={
                    open.name === "keep"
                      ? t("Is nothing wrong?")
                      : talk
                        ? t("Stop the conversation?")
                        : t("Remove the notice?")
                  }
                  schema={forms[open.name]}
                  defaults={{ reason: "" }}
                  save={
                    open.name === "keep"
                      ? t("Nothing is wrong")
                      : talk
                        ? t("Stop the conversation")
                        : t("Remove the notice")
                  }
                  tone={open.name === "keep" ? "primary" : "danger"}
                  onClose={close}
                  onSave={
                    open.name === "keep"
                      ? decide(false, t("It stays, and the report is settled."))
                      : decide(
                          true,
                          talk ? t("The conversation was stopped.") : t("The notice was removed."),
                        )
                  }
                >
                  {(form) => (
                    <>
                      <p>
                        {open.name === "keep"
                          ? t(
                              "Everything stays as it is. Whoever reported it hears that you have looked.",
                            )
                          : talk
                            ? t(
                                "Neither of them can write in it any more. The person it is about reads your reason.",
                              )
                            : t(
                                "The group no longer sees it. The person who wrote it reads your reason.",
                              )}
                      </p>
                      {open.name === "remove" && (
                        <TextArea form={form} name="reason" label={t("Reason")} rows={3} />
                      )}
                    </>
                  )}
                </FormDialog>
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}
