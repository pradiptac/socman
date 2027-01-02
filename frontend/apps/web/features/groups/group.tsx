"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import {
  ActionDialog,
  Done,
  FormDialog,
  Input,
  ReasonDialog,
  TextArea,
  Tick,
} from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { usePolls } from "@/features/polls/data";
import { PollForm } from "@/features/polls/poll-form";
import { PollList } from "@/features/polls/polls";
import { RulesFirst } from "@/features/house-rules/rules";
import {
  api,
  ApiError,
  call,
  type Group,
  type GroupMember,
  type UnitPerson,
} from "@/lib/api/client";
import { optionalText, text } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { count, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { PersonField } from "./groups";

const written = z.object({ title: text(200), body: text(20000) });
const change = z.object({
  name: text(100),
  description: optionalText(1000),
  asks_first: z.boolean(),
});

type Open =
  | { name: "join" | "leave" | "write" | "poll" | "edit" | "close" | "reopen" | "lead" }
  | { name: "remove"; member: GroupMember }
  | { name: "withdraw"; notice: Group["notices"][number] };

export function GroupDetails({ id }: { id: string }) {
  const { me, can: holds } = useCurrent();
  const manages = holds("society.group.manage");
  const openNew = useOpenNew();
  const { open, done, show, close, finish } = useDialogs<Open & { group: Group }>();
  const [lead, setLead] = useState<UnitPerson | null>(null);
  const params = { path: { groupId: id } };
  const query = useQuery({
    queryKey: ["group", id],
    queryFn: async () => (await call(api.GET("/groups/{groupId}", { params }))).data,
  });
  const setStatus = (group: Group, status: Group["status"]) =>
    call(
      api.PATCH("/groups/{groupId}", {
        params,
        body: {
          name: group.name,
          description: group.description,
          asks_first: group.asks_first,
          status,
          version: group.version,
        },
      }),
    );
  return (
    <Loaded query={query}>
      {(group) => {
        const can = (what: Group["can"][number]) =>
          !me.context.read_only && group.can.includes(what);
        const inside = group.member || group.can.includes("write");
        return (
          <>
            <PageHeader
              title={group.name}
              intro={
                group.building_name
                  ? t("Everyone of {building} belongs to it.", { building: group.building_name })
                  : count(group.people, t("person belongs to it"), t("people belong to it"))
              }
              action={
                <div className="flex flex-wrap gap-3">
                  {can("leave") && (
                    <Button onClick={() => show({ name: "leave", group })}>
                      {group.asked ? t("Take back the request") : t("Leave the group")}
                    </Button>
                  )}
                  {can("close") && (
                    <Button onClick={() => show({ name: "close", group })}>
                      {t("Close the group")}
                    </Button>
                  )}
                  {can("reopen") && (
                    <Button onClick={() => show({ name: "reopen", group })}>
                      {t("Open the group again")}
                    </Button>
                  )}
                  {can("change") && (
                    <Button onClick={() => show({ name: "edit", group })}>{t("Edit")}</Button>
                  )}
                  {can("join") && (
                    <Button variant="primary" onClick={() => show({ name: "join", group })}>
                      {group.asks_first ? t("Ask to join") : t("Join")}
                    </Button>
                  )}
                </div>
              }
            />
            <Done message={done} />
            <div className="space-y-8">
              {group.status === "closed" && (
                <Notice tone="warning">{t("This group is closed.")}</Notice>
              )}
              {group.asked && (
                <Notice>
                  {t("You asked to join. Whoever looks after the group decides about it.")}
                </Notice>
              )}
              <Panel className="space-y-3 p-4 sm:p-6">
                {group.description && <Prose>{group.description}</Prose>}
                <p className="text-muted-foreground">
                  {group.lead_names.length > 0
                    ? t("{names} looks after it", { names: group.lead_names.join(", ") }) + "."
                    : t("Nobody looks after it at the moment.")}
                </p>
              </Panel>
              {inside && (
                <Section
                  title={t("Notices")}
                  action={
                    can("write") && (
                      <Button onClick={() => show({ name: "write", group })}>
                        {t("Write to the group")}
                      </Button>
                    )
                  }
                >
                  <Panel>
                    {group.notices.length === 0 ? (
                      <Empty>{t("There are no notices at the moment.")}</Empty>
                    ) : (
                      <ul className="divide-y divide-border">
                        {group.notices.map((notice) => (
                          <li
                            key={notice.id}
                            className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-2"
                          >
                            <div>
                              <Link href={`/notices/${notice.id}`} className="link">
                                {notice.title}
                              </Link>
                              <p className="text-sm text-muted-foreground">
                                {notice.published_at && formatDate(notice.published_at)}
                              </p>
                            </div>
                            {can("write") && (
                              <Button
                                variant="quiet"
                                onClick={() => show({ name: "withdraw", notice, group })}
                              >
                                {t("Withdraw")}
                                <span className="sr-only"> {notice.title}</span>
                              </Button>
                            )}
                          </li>
                        ))}
                      </ul>
                    )}
                  </Panel>
                </Section>
              )}
              {inside && (
                <GroupPolls
                  id={id}
                  onAdd={can("write") ? () => show({ name: "poll", group }) : undefined}
                />
              )}
              {inside && (
                <Section
                  title={t("People")}
                  action={
                    can("choose_leads") && (
                      <Button
                        onClick={() => {
                          setLead(null);
                          show({ name: "lead", group });
                        }}
                      >
                        {t("Choose who looks after it")}
                      </Button>
                    )
                  }
                >
                  <Panel>
                    <ul className="divide-y divide-border">
                      {group.members.map((member) => (
                        <Person
                          key={member.user_id}
                          member={member}
                          decides={can("write")}
                          onAccept={async () => {
                            await call(
                              api.POST("/group-members/{groupMemberId}/accept", {
                                params: { path: { groupMemberId: member.id! } },
                              }),
                            );
                            await finish(
                              t("{name} belongs to the group now.", { name: member.name }),
                            );
                          }}
                          onRemove={
                            member.id && (!member.leads || can("choose_leads"))
                              ? () => show({ name: "remove", member, group })
                              : undefined
                          }
                        />
                      ))}
                    </ul>
                  </Panel>
                </Section>
              )}
            </div>
            {open?.name === "join" && (
              <ActionDialog
                title={t("Join {group}?", { group: open.group.name })}
                confirm={open.group.asks_first ? t("Ask to join") : t("Join")}
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/groups/{groupId}/join", { params }));
                  await finish(
                    open.group.asks_first
                      ? t("Your request was sent.")
                      : t("You belong to the group now."),
                  );
                }}
              >
                <p>
                  {t(
                    "The other people of the group will see your name and your home. You get the notices and polls of the group.",
                  )}
                </p>
              </ActionDialog>
            )}
            {open?.name === "leave" && (
              <ActionDialog
                title={open.group.asked ? t("Take back the request?") : t("Leave the group?")}
                confirm={open.group.asked ? t("Take back") : t("Leave")}
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/groups/{groupId}/leave", { params }));
                  await finish(t("You no longer belong to the group."));
                }}
              >
                <p>{t("You will get no more notices and polls of this group.")}</p>
              </ActionDialog>
            )}
            {open?.name === "write" && (
              <RulesFirst office={manages} onClose={close}>
                <FormDialog
                  title={t("Write to the group")}
                  schema={written}
                  defaults={{ title: "", body: "" }}
                  save={t("Publish")}
                  onClose={close}
                  onSave={async (body, key) => {
                    await call(
                      api.POST("/groups/{groupId}/notices", {
                        params: { ...params, header: { "Idempotency-Key": key } },
                        body,
                      }),
                    );
                    await finish(t("The notice was published."));
                  }}
                >
                  {(form) => (
                    <>
                      <p>
                        {t(
                          "The people of the group get it at once. The text cannot change afterwards.",
                        )}
                      </p>
                      <Input form={form} name="title" label={t("Title")} />
                      <TextArea form={form} name="body" label={t("Text")} />
                    </>
                  )}
                </FormDialog>
              </RulesFirst>
            )}
            {open?.name === "poll" && (
              <RulesFirst office={holds("society.poll.manage")} onClose={close}>
                <PollForm
                  groupId={id}
                  onClose={close}
                  onDone={(poll) => openNew(`/polls/${poll}`)}
                />
              </RulesFirst>
            )}
            {open?.name === "edit" && (
              <FormDialog
                title={t("Edit group")}
                schema={change}
                defaults={{
                  name: open.group.name,
                  description: open.group.description ?? "",
                  asks_first: open.group.asks_first,
                }}
                save={t("Save changes")}
                onClose={close}
                onSave={async (values) => {
                  const { status, version } = open.group;
                  await call(
                    api.PATCH("/groups/{groupId}", {
                      params,
                      body: { ...values, status, version },
                    }),
                  );
                  await finish(t("Changes saved."));
                }}
              >
                {(form) => (
                  <>
                    <Input form={form} name="name" label={t("Name")} />
                    <TextArea
                      form={form}
                      name="description"
                      label={t("What it is for (optional)")}
                      rows={3}
                    />
                    {!open.group.building_id && (
                      <Tick
                        form={form}
                        name="asks_first"
                        label={t("Whoever looks after it decides who may join")}
                      />
                    )}
                  </>
                )}
              </FormDialog>
            )}
            {(open?.name === "close" || open?.name === "reopen") && (
              <ActionDialog
                title={open.name === "close" ? t("Close the group?") : t("Open the group again?")}
                confirm={open.name === "close" ? t("Close the group") : t("Open the group again")}
                tone={open.name === "close" ? "danger" : "primary"}
                onClose={close}
                onSave={async () => {
                  await setStatus(open.group, open.name === "close" ? "closed" : "active");
                  await finish(t("Changes saved."));
                }}
              >
                <p>
                  {open.name === "close"
                    ? t("Residents no longer see it. Its notices and polls stay in the records.")
                    : t("The people who belonged to it belong to it again.")}
                </p>
              </ActionDialog>
            )}
            {open?.name === "lead" && (
              <FormDialog
                title={t("Choose who looks after it")}
                schema={z.object({})}
                defaults={{}}
                save={t("Save")}
                onClose={close}
                onSave={async () => {
                  if (!lead) throw new ApiError(0, "LEAD", t("Choose who looks after the group."));
                  await call(
                    api.POST("/groups/{groupId}/leads", {
                      params,
                      body: { user_id: lead.user_id },
                    }),
                  );
                  await finish(t("{name} looks after it now.", { name: lead.name }));
                }}
              >
                {() => <PersonField value={lead} onChange={setLead} />}
              </FormDialog>
            )}
            {open?.name === "remove" && (
              <ActionDialog
                title={removal(open.member).title}
                confirm={removal(open.member).confirm}
                onClose={close}
                onSave={async () => {
                  await call(
                    api.DELETE("/group-members/{groupMemberId}", {
                      params: { path: { groupMemberId: open.member.id! } },
                    }),
                  );
                  await finish(t("Changes saved."));
                }}
              >
                <p>{t("{name} gets a message about it.", { name: open.member.name })}</p>
              </ActionDialog>
            )}
            {open?.name === "withdraw" && (
              <ReasonDialog
                title={t("Withdraw this notice?")}
                confirm={t("Withdraw")}
                onClose={close}
                onSave={async (reason) => {
                  await call(
                    api.POST("/group-notices/{noticeId}/withdraw", {
                      params: { path: { noticeId: open.notice.id } },
                      body: { reason },
                    }),
                  );
                  await finish(t("The notice was withdrawn."));
                }}
              >
                <p>{t("Residents no longer see it. It stays in the records with your reason.")}</p>
              </ReasonDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}

function removal({ leads, asked, name }: GroupMember) {
  if (leads)
    return {
      title: t("Should {name} no longer look after it?", { name }),
      confirm: t("Take the task away"),
    };
  if (asked) return { title: t("Turn {name} down?", { name }), confirm: t("Turn down") };
  return { title: t("Take {name} out of the group?", { name }), confirm: t("Take out") };
}

function GroupPolls({ id, onAdd }: { id: string; onAdd?: () => void }) {
  const polls = usePolls(id);
  return (
    <Section
      title={t("Polls")}
      action={onAdd && <Button onClick={onAdd}>{t("Write a poll")}</Button>}
    >
      <Loaded query={polls}>
        {({ items }) => (
          <Panel>
            {items.length === 0 ? (
              <Empty>{t("There are no polls at the moment.")}</Empty>
            ) : (
              <PollList items={items.map((poll) => ({ ...poll, group_name: "" }))} />
            )}
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

function Person({
  member,
  decides,
  onAccept,
  onRemove,
}: {
  member: GroupMember;
  decides: boolean;
  onAccept: () => Promise<unknown>;
  onRemove?: () => void;
}) {
  const [accepting, setAccepting] = useState(false);
  return (
    <li className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 px-4 py-2">
      <div className="flex min-h-11 flex-wrap items-center gap-x-3">
        <span className="font-medium">{member.name}</span>
        <span className="text-muted-foreground">{member.units.join(", ")}</span>
        {member.leads && <Badge>{t("Looks after it")}</Badge>}
        {member.asked && <Badge attention>{t("Would like to join")}</Badge>}
      </div>
      {decides && (
        <div className="flex flex-wrap gap-3">
          {onRemove && (
            <Button variant="quiet" onClick={onRemove}>
              {member.asked
                ? t("Turn down")
                : member.leads
                  ? t("Take the task away")
                  : t("Take out")}
              <span className="sr-only"> {member.name}</span>
            </Button>
          )}
          {member.asked && (
            <Button onClick={() => setAccepting(true)}>
              {t("Let in")}
              <span className="sr-only"> {member.name}</span>
            </Button>
          )}
        </div>
      )}
      {accepting && (
        <ActionDialog
          title={t("Let {name} join?", { name: member.name })}
          confirm={t("Let in")}
          tone="primary"
          onClose={() => setAccepting(false)}
          onSave={onAccept}
        >
          <p>{t("{name} gets a message about it.", { name: member.name })}</p>
        </ActionDialog>
      )}
    </li>
  );
}
