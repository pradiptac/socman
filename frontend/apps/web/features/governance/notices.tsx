"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useEffect, useState } from "react";
import { z } from "zod";

import {
  ActionDialog,
  Done,
  FormDialog,
  Input,
  ReasonDialog,
  Select,
  TextArea,
  type Form,
} from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  FormError,
  Loaded,
  LoadMore,
  Notice as Message,
  PageHeader,
  Panel,
  Prose,
} from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, errorMessage, type Notice, type NoticeListItem } from "@/lib/api/client";
import { optionalDay, text } from "@/lib/forms";
import { formatDate, formatDay } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";
import { useOpenNew } from "@/lib/use-open-new";

import { categories } from "./words";

export function useNotices(enabled = true) {
  const { societyId } = useCurrent();
  return usePages(
    ["notices", societyId],
    (cursor) =>
      call(
        api.GET("/societies/{societyId}/notices", {
          params: { path: { societyId }, query: { cursor } },
        }),
      ),
    enabled,
  );
}

const draft = z.object({
  category: z.enum(codesOf(categories)),
  title: text(200),
  body: text(20000),
  needs_acknowledgement: z.boolean(),
  expires_on: optionalDay,
});

function DraftFields({ form }: { form: Form<z.input<typeof draft>> }) {
  return (
    <>
      <Select form={form} name="category" label="About" options={choices(categories)} />
      <Input form={form} name="title" label="Title" />
      <TextArea form={form} name="body" label="Text" rows={8} />
      <Input
        form={form}
        name="expires_on"
        type="date"
        label="Last day (optional)"
        hint="The notice leaves the list after this day."
      />
      <label className="flex gap-3">
        <input
          type="checkbox"
          className="mt-1 size-4 shrink-0 accent-accent"
          {...form.register("needs_acknowledgement")}
        />
        <span>
          <span className="block font-medium">Ask readers to confirm</span>
          <span className="block text-sm text-muted">
            Each reader presses a button that says they have read it. Everyone gets an email, also
            those who turned emails about notices off.
          </span>
        </span>
      </label>
    </>
  );
}

/** What the reader still has to do with a notice, or where it stands. */
export function NoticeState({ notice }: { notice: NoticeListItem }) {
  if (notice.status === "draft") return <Badge attention>Draft</Badge>;
  if (notice.status === "withdrawn") return <Badge>Withdrawn</Badge>;
  if (notice.needs_acknowledgement && !notice.acknowledged_at) {
    return <Badge attention>Please confirm</Badge>;
  }
  return notice.read_at ? null : <Badge>New</Badge>;
}

export function NoticeList({ rows }: { rows: NoticeListItem[] }) {
  return (
    <ul className="divide-y divide-line">
      {rows.map((notice) => (
        <li key={notice.id} className="px-4 py-3">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <Link href={`/notices/${notice.id}`} className="link">
              {notice.title}
            </Link>
            <NoticeState notice={notice} />
          </div>
          <p className="text-sm text-muted">
            {categories[notice.category]},{" "}
            {notice.published_at
              ? formatDate(notice.published_at)
              : `written ${formatDate(notice.created_at)}`}
          </p>
        </li>
      ))}
    </ul>
  );
}

export function Notices() {
  const { me, may, societyId } = useCurrent();
  const openNew = useOpenNew();
  const [adding, setAdding] = useState(false);
  const notices = useNotices();
  return (
    <>
      <PageHeader
        title="Notices"
        intro={`What everyone in ${me.context.society_name} should know.`}
        action={
          may("society.notice.create") && (
            <Button variant="primary" onClick={() => setAdding(true)}>
              Write a notice
            </Button>
          )
        }
      />
      <Loaded query={notices}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>There are no notices at the moment.</Empty>
            ) : (
              <NoticeList rows={rows} />
            )}
            <LoadMore query={notices} words="Show earlier notices" />
          </Panel>
        )}
      </Loaded>
      {adding && (
        <FormDialog
          title="Write a notice"
          schema={draft}
          defaults={{
            category: "general",
            title: "",
            body: "",
            needs_acknowledgement: false,
            expires_on: "",
          }}
          save="Save draft"
          onClose={() => setAdding(false)}
          onSave={async (body, key) => {
            const { data } = await call(
              api.POST("/societies/{societyId}/notices", {
                params: { path: { societyId }, header: { "Idempotency-Key": key } },
                body,
              }),
            );
            openNew(`/notices/${data.id}`);
          }}
        >
          {(form) => <DraftFields form={form} />}
        </FormDialog>
      )}
    </>
  );
}

export function NoticeDetails({ id }: { id: string }) {
  const { me, may } = useCurrent();
  const client = useQueryClient();
  const { open, done, show, close, finish } = useDialogs<{
    name: "edit" | "publish" | "withdraw" | "retry";
    notice: Notice;
  }>();
  const params = { path: { noticeId: id } };
  const query = useQuery({
    queryKey: ["notice", id],
    queryFn: async () => (await call(api.GET("/notices/{noticeId}", { params }))).data,
  });
  const { mutate: read, ...reading } = useMutation({
    mutationFn: (acknowledge: boolean) =>
      call(api.POST("/notices/{noticeId}/read", { params, body: { acknowledge } })),
    onSuccess: () => client.invalidateQueries(),
  });

  const unread = query.data?.status === "published" && !query.data.read_at && !me.context.read_only;
  useEffect(() => {
    if (unread) read(false);
  }, [unread, read]);

  return (
    <Loaded query={query}>
      {(notice) => {
        const live = notice.status !== "withdrawn";
        const isDraft = notice.status === "draft";
        return (
          <>
            <PageHeader
              title={notice.title}
              intro={
                notice.published_at
                  ? `${categories[notice.category]}. Published by ${notice.published_by} on ${formatDate(notice.published_at)}.`
                  : `${categories[notice.category]}. Not published.`
              }
              action={
                <div className="flex flex-wrap gap-3">
                  {live && may("society.notice.publish") && (
                    <Button onClick={() => show({ name: "withdraw", notice })}>Withdraw</Button>
                  )}
                  {isDraft && may("society.notice.create") && (
                    <Button onClick={() => show({ name: "edit", notice })}>Edit</Button>
                  )}
                  {isDraft && may("society.notice.publish") && (
                    <Button variant="primary" onClick={() => show({ name: "publish", notice })}>
                      Publish
                    </Button>
                  )}
                </div>
              }
            />
            <Done message={done} />
            <div className="space-y-6">
              {isDraft && (
                <Message tone="warning">This is a draft. Residents do not see it.</Message>
              )}
              {!live && (
                <Message tone="warning">
                  This notice was withdrawn: {notice.withdrawn_reason}
                </Message>
              )}
              <Panel className="space-y-4 p-6">
                <Prose>{notice.body}</Prose>
                {notice.expires_on && (
                  <p className="text-sm text-muted">Valid through {formatDay(notice.expires_on)}</p>
                )}
              </Panel>
              {notice.status === "published" &&
                notice.needs_acknowledgement &&
                (notice.acknowledged_at ? (
                  <p>You confirmed this notice on {formatDate(notice.acknowledged_at)}.</p>
                ) : (
                  !me.context.read_only && (
                    <Button variant="primary" busy={reading.isPending} onClick={() => read(true)}>
                      I have read this
                    </Button>
                  )
                ))}
              <FormError message={reading.error ? errorMessage(reading.error) : undefined} />
              {notice.reads && !isDraft && (
                <p className="text-muted">
                  {notice.reads.read === 1 ? "1 person" : `${notice.reads.read} people`} opened it
                  {notice.needs_acknowledgement && `, ${notice.reads.acknowledged} confirmed it`}.
                </p>
              )}
              {notice.emails && notice.emails.sent + notice.emails.waiting > 0 && (
                <p className="text-muted">
                  {notice.emails.sent} {notice.emails.sent === 1 ? "email was" : "emails were"} sent
                  {notice.emails.waiting > 0 && `, ${notice.emails.waiting} on the way`}.
                </p>
              )}
              {live && notice.emails && notice.emails.failed > 0 && (
                <Message tone="warning">
                  <p>
                    {notice.emails.failed === 1
                      ? "1 email could not be sent."
                      : `${notice.emails.failed} emails could not be sent.`}{" "}
                    The notice is in the app all the same.
                  </p>
                  {may("society.notice.publish") && (
                    <Button variant="quiet" onClick={() => show({ name: "retry", notice })}>
                      Send again
                    </Button>
                  )}
                </Message>
              )}
            </div>
            {open?.name === "edit" && (
              <FormDialog
                title="Edit notice"
                schema={draft}
                defaults={{
                  category: open.notice.category,
                  title: open.notice.title,
                  body: open.notice.body,
                  needs_acknowledgement: open.notice.needs_acknowledgement,
                  expires_on: open.notice.expires_on ?? "",
                }}
                save="Save changes"
                onClose={close}
                onSave={async (values) => {
                  await call(
                    api.PATCH("/notices/{noticeId}", {
                      params,
                      body: { ...values, version: open.notice.version },
                    }),
                  );
                  await finish("Changes saved.");
                }}
              >
                {(form) => <DraftFields form={form} />}
              </FormDialog>
            )}
            {open?.name === "publish" && (
              <ActionDialog
                title="Publish this notice?"
                confirm="Publish"
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/notices/{noticeId}/publish", { params }));
                  await finish("The notice was published.");
                }}
              >
                <p>
                  Everyone in {me.context.society_name} can read it at once and is told by email.
                  The text cannot change afterwards.
                </p>
              </ActionDialog>
            )}
            {open?.name === "retry" && (
              <ActionDialog
                title="Send the failed emails again?"
                confirm="Send again"
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/notices/{noticeId}/emails/retry", { params }));
                  await finish("The emails are on their way again.");
                }}
              >
                <p>Only people who did not get the email are written to.</p>
              </ActionDialog>
            )}
            {open?.name === "withdraw" && (
              <ReasonDialog
                title="Withdraw this notice?"
                confirm="Withdraw"
                onClose={close}
                onSave={async (reason) => {
                  await call(
                    api.POST("/notices/{noticeId}/withdraw", { params, body: { reason } }),
                  );
                  await finish("The notice was withdrawn.");
                }}
              >
                <p>Residents no longer see it. It stays in the records with your reason.</p>
              </ReasonDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}
