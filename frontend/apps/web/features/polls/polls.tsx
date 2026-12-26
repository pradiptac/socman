"use client";

import Link from "next/link";
import { useState } from "react";

import { Badge, Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import type { PollListItem } from "@/lib/api/client";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useOpenNew } from "@/lib/use-open-new";

import { usePolls } from "./data";
import { PollForm } from "./poll-form";
import { answersWords, statusWords, whenWords } from "./words";

export function PollList({ items }: { items: PollListItem[] }) {
  return (
    <ul className="divide-y divide-border">
      {items.map((poll) => (
        <li key={poll.id} className="px-4 py-3">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <Link href={`/polls/${poll.id}`} className="link">
              {poll.title}
            </Link>
            {poll.waits_for_reader ? (
              <Badge attention>{t("Your answer is missing")}</Badge>
            ) : (
              <Badge attention={poll.status === "draft"}>{statusWords[poll.status]}</Badge>
            )}
          </div>
          <p className="text-sm text-muted-foreground">
            {[poll.group_name, poll.status !== "draft" && answersWords(poll), whenWords(poll)]
              .filter(Boolean)
              .join(", ")}
          </p>
        </li>
      ))}
    </ul>
  );
}

export function Polls() {
  const { may } = useCurrent();
  const [adding, setAdding] = useState(false);
  const openNew = useOpenNew();
  const polls = usePolls();
  return (
    <>
      <PageHeader
        title={t("Polls")}
        intro={t("What the people here think. A poll shows opinions and is not a legal vote.")}
        action={
          polls.data?.can_create &&
          may("society.poll.manage") && (
            <Button variant="primary" onClick={() => setAdding(true)}>
              {t("Write a poll")}
            </Button>
          )
        }
      />
      <Loaded query={polls}>
        {({ items, more }) => (
          <Panel>
            {items.length === 0 ? (
              <Empty>{t("There are no polls at the moment.")}</Empty>
            ) : (
              <PollList items={items} />
            )}
            {more && (
              <p className="border-t border-border p-4 text-sm text-muted-foreground">
                {t("Older polls are not in this list.")}
              </p>
            )}
          </Panel>
        )}
      </Loaded>
      {adding && (
        <PollForm onClose={() => setAdding(false)} onDone={(id) => openNew(`/polls/${id}`)} />
      )}
    </>
  );
}
