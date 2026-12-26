"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";

import {
  Badge,
  Button,
  Empty,
  FormError,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
} from "@/components/ui";
import { api, call, errorMessage } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";

import { MessageTabs } from "./frame";

/** How many messages are new. It looks again every minute while the tab is visible. */
export function useUnread() {
  const { me, societyId } = useCurrent();
  const query = useQuery({
    queryKey: ["messages", societyId, "unread"],
    queryFn: async () => (await call(api.GET("/notifications/unread"))).data.count,
    enabled: me.context.kind === "society",
    refetchInterval: 60_000,
  });
  return query.data ?? 0;
}

export function Messages() {
  const { me, societyId } = useCurrent();
  const client = useQueryClient();
  // Messages that arrive while someone reads the list stay new.
  const [opened] = useState(() => new Date().toISOString());
  const messages = usePages(["messages", societyId, "list"], (cursor) =>
    call(api.GET("/notifications", { params: { query: { cursor } } })),
  );
  const refresh = () => client.invalidateQueries({ queryKey: ["messages", societyId] });
  const read = useMutation({
    mutationFn: (notificationId: string) =>
      call(
        api.POST("/notifications/{notificationId}/read", { params: { path: { notificationId } } }),
      ),
    onSuccess: refresh,
  });
  const readAll = useMutation({
    mutationFn: () => call(api.POST("/notifications/read", { body: { until: opened } })),
    onSuccess: refresh,
  });
  const fresh = messages.data?.some((message) => !message.read_at) && !me.context.read_only;
  return (
    <>
      <MessageTabs />
      <PageHeader
        title={t("Messages")}
        intro={
          <>
            {tx(
              "What {society_name} told you. <1>Choose how messages reach you</1>",
              { society_name: me.context.society_name },
              {
                1: (inner) => (
                  <Link href="/emails" className="link">
                    {inner}
                  </Link>
                ),
              },
            )}
          </>
        }
        action={
          fresh && (
            <Button busy={readAll.isPending} onClick={() => readAll.mutate()}>
              {t("Mark all as read")}
            </Button>
          )
        }
      />
      <FormError message={readAll.error ? errorMessage(readAll.error) : undefined} />
      <Loaded query={messages}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {t("Nothing yet. New notices, meetings and answers to your requests appear here.")}
              </Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((message) => (
                  <li key={message.id} className="px-4 py-3">
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                      <Link
                        href={message.path}
                        className={`link ${message.read_at ? "" : "font-semibold"}`}
                        onClick={() =>
                          !message.read_at && !me.context.read_only && read.mutate(message.id)
                        }
                      >
                        {message.title}
                      </Link>
                      {!message.read_at && <Badge attention>{t("New")}</Badge>}
                    </div>
                    <p className="text-sm text-muted-foreground">
                      {formatDateTime(message.created_at)}
                    </p>
                  </li>
                ))}
              </ul>
            )}
            <LoadMore query={messages} words={t("Show earlier messages")} />
          </Panel>
        )}
      </Loaded>
    </>
  );
}
