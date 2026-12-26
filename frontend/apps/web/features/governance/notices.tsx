"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useEffect, useState } from "react";
import { Controller } from "react-hook-form";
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
import { PlacesField, type Places } from "@/features/property/places-field";
import { Deliveries } from "@/features/messages/deliveries";
import { choices, codesOf } from "@/features/property/words";
import { api, call, errorMessage, type Notice, type NoticeListItem } from "@/lib/api/client";
import { optionalDay, text } from "@/lib/forms";
import { formatDate, formatDay } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";
import { useOpenNew } from "@/lib/use-open-new";

import { audienceOf, audiences, categories } from "./words";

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
  urgent: z.boolean(),
  expires_on: optionalDay,
  audience: z.enum(codesOf(audiences)),
  places: z.custom<Places>(),
});

/** As the API takes it. */
const addressed = ({ places, ...values }: z.output<typeof draft>) => ({
  ...values,
  building_ids: places.map((place) => place.building_id).filter((id) => id !== null),
  unit_ids: places.map((place) => place.unit_id).filter((id) => id !== null),
});

function DraftFields({ form }: { form: Form<z.input<typeof draft>> }) {
  return (
    <>
      <Select form={form} name="category" label="About" options={choices(categories)} />
      <Input form={form} name="title" label="Title" />
      <TextArea form={form} name="body" label="Text" rows={8} />
      <Select form={form} name="audience" label="Who should read it" options={choices(audiences)} />
      <Controller
        control={form.control}
        name="places"
        render={({ field }) => <PlacesField value={field.value} onChange={field.onChange} />}
      />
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
          className="mt-1 size-4 shrink-0 accent-primary"
          {...form.register("needs_acknowledgement")}
        />
        <span>
          <span className="block font-medium">Ask readers to confirm</span>
          <span className="block text-sm text-muted-foreground">
            Each reader presses a button that says they have read it. Everyone gets an email, also
            those who turned emails about notices off.
          </span>
        </span>
      </label>
      <label className="flex gap-3">
        <input
          type="checkbox"
          className="mt-1 size-4 shrink-0 accent-primary"
          {...form.register("urgent")}
        />
        <span>
          <span className="block font-medium">This is an emergency</span>
          <span className="block text-sm text-muted-foreground">
            For danger, and for what cannot wait. Everyone gets an email, and those who agreed also
            an SMS or WhatsApp message.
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
  if (notice.read_at) return null;
  return notice.urgent ? <Badge attention>Emergency</Badge> : <Badge>New</Badge>;
}

/** True when only some people get it. Readers are not told who else does. */
const aimed = (notice: NoticeListItem) =>
  notice.audience !== "everyone" || notice.place_names.length > 0;

export function NoticeList({ rows }: { rows: NoticeListItem[] }) {
  return (
    <ul className="divide-y divide-border">
      {rows.map((notice) => (
        <li key={notice.id} className="px-4 py-3">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <Link href={`/notices/${notice.id}`} className="link">
              {notice.title}
            </Link>
            <NoticeState notice={notice} />
          </div>
          <p className="text-sm text-muted-foreground">
            {categories[notice.category]},{" "}
            {notice.published_at
              ? formatDate(notice.published_at)
              : `written ${formatDate(notice.created_at)}`}
            {aimed(notice) && `, for ${audienceOf(notice)}`}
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
        intro={`What you should know in ${me.context.society_name}.`}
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
            urgent: false,
            expires_on: "",
            audience: "everyone",
            places: [],
          }}
          save="Save draft"
          onClose={() => setAdding(false)}
          onSave={async (values, key) => {
            const body = addressed(values);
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
        const failed = notice.deliveries?.reduce((sum, channel) => sum + channel.failed, 0) ?? 0;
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
              {live && notice.urgent && <Message tone="error">This is an emergency.</Message>}
              <Panel className="space-y-4 p-6">
                <Prose>{notice.body}</Prose>
                {aimed(notice) && (
                  <p className="text-sm text-muted-foreground">
                    For {audienceOf(notice)}
                    {typeof notice.reaches === "number" &&
                      `. ${notice.reaches === 1 ? "1 person" : `${notice.reaches} people`} with a login today`}
                    .
                  </p>
                )}
                {notice.expires_on && (
                  <p className="text-sm text-muted-foreground">
                    Valid through {formatDay(notice.expires_on)}
                  </p>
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
                <p className="text-muted-foreground">
                  {notice.reads.read === 1 ? "1 person" : `${notice.reads.read} people`} opened it
                  {notice.needs_acknowledgement && `, ${notice.reads.acknowledged} confirmed it`}.
                </p>
              )}
              {notice.deliveries && !isDraft && <Deliveries channels={notice.deliveries} />}
              {live && failed > 0 && (
                <Message tone="warning">
                  <p>
                    {failed === 1
                      ? "1 message could not be delivered."
                      : `${failed} messages could not be delivered.`}{" "}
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
                  urgent: open.notice.urgent,
                  expires_on: open.notice.expires_on ?? "",
                  audience: open.notice.audience,
                  places: open.notice.places ?? [],
                }}
                save="Save changes"
                onClose={close}
                onSave={async (values) => {
                  await call(
                    api.PATCH("/notices/{noticeId}", {
                      params,
                      body: { ...addressed(values), version: open.notice.version },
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
                  {aimed(open.notice)
                    ? `For ${audienceOf(open.notice)}: ${open.notice.reaches === 1 ? "1 person" : `${open.notice.reaches ?? 0} people`} with a login today. They`
                    : `Everyone in ${me.context.society_name}`}{" "}
                  can read it at once and {aimed(open.notice) ? "are" : "is"} told by email
                  {open.notice.urgent && ", and by SMS or WhatsApp if they agreed to that"}. The
                  text cannot change afterwards.
                </p>
              </ActionDialog>
            )}
            {open?.name === "retry" && (
              <ActionDialog
                title="Send the failed messages again?"
                confirm="Send again"
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/notices/{noticeId}/deliveries/retry", { params }));
                  await finish("The messages are on their way again.");
                }}
              >
                <p>Only what did not arrive is sent again.</p>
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
