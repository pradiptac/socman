"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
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
import { BlockDialog, ReportPost } from "@/features/house-rules/block";
import { PlacesField, type Places } from "@/features/property/places-field";
import { Deliveries } from "@/features/messages/deliveries";
import { choices, codesOf } from "@/features/property/words";
import { api, call, errorMessage, type Notice, type NoticeListItem } from "@/lib/api/client";
import { optionalDay, text } from "@/lib/forms";
import { formatDate, formatDay } from "@/lib/format";
import { t } from "@/lib/language";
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
      <Select form={form} name="category" label={t("About")} options={choices(categories)} />
      <Input form={form} name="title" label={t("Title")} />
      <TextArea form={form} name="body" label={t("Text")} rows={8} />
      <Select
        form={form}
        name="audience"
        label={t("Who should read it")}
        options={choices(audiences)}
      />
      <Controller
        control={form.control}
        name="places"
        render={({ field }) => <PlacesField value={field.value} onChange={field.onChange} />}
      />
      <Input
        form={form}
        name="expires_on"
        type="date"
        label={t("Last day (optional)")}
        hint={t("The notice leaves the list after this day.")}
      />
      <label className="flex gap-3">
        <input
          type="checkbox"
          className="mt-1 size-4 shrink-0 accent-primary"
          {...form.register("needs_acknowledgement")}
        />
        <span>
          <span className="block font-medium">{t("Ask readers to confirm")}</span>
          <span className="block text-sm text-muted-foreground">
            {t(
              "Each reader presses a button that says they have read it. Everyone gets an email, also those who turned emails about notices off.",
            )}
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
          <span className="block font-medium">{t("This is an emergency")}</span>
          <span className="block text-sm text-muted-foreground">
            {t(
              "For danger, and for what cannot wait. Everyone gets an email, and those who agreed also an SMS or WhatsApp message.",
            )}
          </span>
        </span>
      </label>
    </>
  );
}

/** What the reader still has to do with a notice, or where it stands. */
export function NoticeState({ notice }: { notice: NoticeListItem }) {
  if (notice.status === "draft") return <Badge attention>{t("Draft")}</Badge>;
  if (notice.status === "withdrawn") return <Badge>{t("Withdrawn")}</Badge>;
  if (notice.needs_acknowledgement && !notice.acknowledged_at) {
    return <Badge attention>{t("Please confirm")}</Badge>;
  }
  if (notice.read_at) return null;
  return notice.urgent ? <Badge attention>{t("Emergency")}</Badge> : <Badge>{t("New")}</Badge>;
}

/** True when only some people get it. Readers are not told who else does. */
const aimed = (notice: NoticeListItem) =>
  notice.audience !== "everyone" || notice.place_names.length > 0 || !!notice.group_name;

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
              : t("written {created_at}", { created_at: formatDate(notice.created_at) })}
            {aimed(notice) && t(", for {value}", { value: audienceOf(notice) })}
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
        title={t("Notices")}
        intro={t("What you should know in {society_name}.", {
          society_name: me.context.society_name,
        })}
        action={
          may("society.notice.create") && (
            <Button variant="primary" onClick={() => setAdding(true)}>
              {t("Write a notice")}
            </Button>
          )
        }
      />
      <Loaded query={notices}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("There are no notices at the moment.")}</Empty>
            ) : (
              <NoticeList rows={rows} />
            )}
            <LoadMore query={notices} words={t("Show earlier notices")} />
          </Panel>
        )}
      </Loaded>
      {adding && (
        <FormDialog
          title={t("Write a notice")}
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
          save={t("Save draft")}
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
  const router = useRouter();
  const { open, done, show, close, finish } = useDialogs<{
    name: "edit" | "publish" | "withdraw" | "retry" | "block" | "report";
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
                  ? t("{category}. Published by {published_by} on {published_at}.", {
                      category: categories[notice.category],
                      published_by: notice.published_by,
                      published_at: formatDate(notice.published_at),
                    })
                  : t("{category}. Not published.", { category: categories[notice.category] })
              }
              action={
                <div className="flex flex-wrap gap-3">
                  {live && may("society.notice.publish") && (
                    <Button onClick={() => show({ name: "withdraw", notice })}>
                      {t("Withdraw")}
                    </Button>
                  )}
                  {isDraft && may("society.notice.create") && (
                    <Button onClick={() => show({ name: "edit", notice })}>{t("Edit")}</Button>
                  )}
                  {isDraft && may("society.notice.publish") && (
                    <Button variant="primary" onClick={() => show({ name: "publish", notice })}>
                      {t("Publish")}
                    </Button>
                  )}
                </div>
              }
            />
            <Done message={done} />
            <div className="space-y-6">
              {isDraft && (
                <Message tone="warning">{t("This is a draft. Residents do not see it.")}</Message>
              )}
              {!live && (
                <Message tone="warning">
                  {t("This notice was withdrawn: {withdrawn_reason}", {
                    withdrawn_reason: notice.withdrawn_reason,
                  })}
                </Message>
              )}
              {live && notice.urgent && (
                <Message tone="error">{t("This is an emergency.")}</Message>
              )}
              <Panel className="space-y-4 p-6">
                <Prose>{notice.body}</Prose>
                {aimed(notice) && (
                  <p className="text-sm text-muted-foreground">
                    {t("For {value}{value2}.", {
                      value: audienceOf(notice),
                      value2:
                        typeof notice.reaches === "number" &&
                        t(". {value} with a login today", {
                          value:
                            notice.reaches === 1
                              ? t("1 person")
                              : t("{reaches} people", { reaches: notice.reaches }),
                        }),
                    })}
                  </p>
                )}
                {notice.expires_on && (
                  <p className="text-sm text-muted-foreground">
                    {t("Valid through {expires_on}", { expires_on: formatDay(notice.expires_on) })}
                  </p>
                )}
              </Panel>
              {notice.by_neighbour && !me.context.read_only && may("community.advert.create") && (
                <div className="flex flex-wrap gap-3">
                  {notice.reported ? (
                    <p className="w-full text-sm text-muted-foreground">
                      {t("You reported this notice. The office decides about it.")}
                    </p>
                  ) : (
                    <Button variant="quiet" onClick={() => show({ name: "report", notice })}>
                      {t("Report it to the office")}
                    </Button>
                  )}
                  <Button variant="quiet" onClick={() => show({ name: "block", notice })}>
                    {t("Block {name}", { name: notice.published_by })}
                  </Button>
                </div>
              )}
              {notice.status === "published" &&
                notice.needs_acknowledgement &&
                (notice.acknowledged_at ? (
                  <p>
                    {t("You confirmed this notice on {acknowledged_at}.", {
                      acknowledged_at: formatDate(notice.acknowledged_at),
                    })}
                  </p>
                ) : (
                  !me.context.read_only && (
                    <Button variant="primary" busy={reading.isPending} onClick={() => read(true)}>
                      {t("I have read this")}
                    </Button>
                  )
                ))}
              <FormError message={reading.error ? errorMessage(reading.error) : undefined} />
              {notice.reads && !isDraft && (
                <p className="text-muted-foreground">
                  {t("{value} opened it{needs_acknowledgement}.", {
                    value:
                      notice.reads.read === 1
                        ? t("1 person")
                        : t("{read} people", { read: notice.reads.read }),
                    needs_acknowledgement:
                      notice.needs_acknowledgement &&
                      t(", {acknowledged} confirmed it", {
                        acknowledged: notice.reads.acknowledged,
                      }),
                  })}
                </p>
              )}
              {notice.deliveries && !isDraft && <Deliveries channels={notice.deliveries} />}
              {live && failed > 0 && (
                <Message tone="warning">
                  <p>
                    {t("{value} The notice is in the app all the same.", {
                      value:
                        failed === 1
                          ? t("1 message could not be delivered.")
                          : t("{failed} messages could not be delivered.", { failed }),
                    })}
                  </p>
                  {may("society.notice.publish") && (
                    <Button variant="quiet" onClick={() => show({ name: "retry", notice })}>
                      {t("Send again")}
                    </Button>
                  )}
                </Message>
              )}
            </div>
            {open?.name === "report" && (
              <ReportPost
                of={{ notice_id: id }}
                onClose={close}
                onDone={() => finish(t("The notice was reported."))}
              >
                <p>{t("The office sees that it was you. The author does not.")}</p>
              </ReportPost>
            )}
            {open?.name === "block" && (
              <BlockDialog
                name={open.notice.published_by}
                of={{ notice_id: id }}
                onClose={close}
                // The notice is no longer there for the reader.
                onDone={() => router.replace("/house-rules")}
              />
            )}
            {open?.name === "edit" && (
              <FormDialog
                title={t("Edit notice")}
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
                save={t("Save changes")}
                onClose={close}
                onSave={async (values) => {
                  await call(
                    api.PATCH("/notices/{noticeId}", {
                      params,
                      body: { ...addressed(values), version: open.notice.version },
                    }),
                  );
                  await finish(t("Changes saved."));
                }}
              >
                {(form) => <DraftFields form={form} />}
              </FormDialog>
            )}
            {open?.name === "publish" && (
              <ActionDialog
                title={t("Publish this notice?")}
                confirm={t("Publish")}
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/notices/{noticeId}/publish", { params }));
                  await finish(t("The notice was published."));
                }}
              >
                <p>
                  {t(
                    "{value} can read it at once and {value2} told by email{urgent}. The text cannot change afterwards.",
                    {
                      value: aimed(open.notice)
                        ? t("For {value}: {value2} with a login today. They", {
                            value: audienceOf(open.notice),
                            value2:
                              open.notice.reaches === 1
                                ? t("1 person")
                                : t("{reaches} people", { reaches: open.notice.reaches ?? 0 }),
                          })
                        : t("Everyone in {society_name}", {
                            society_name: me.context.society_name,
                          }),
                      value2: aimed(open.notice) ? t("are") : t("is"),
                      urgent:
                        open.notice.urgent && t(", and by SMS or WhatsApp if they agreed to that"),
                    },
                  )}
                </p>
              </ActionDialog>
            )}
            {open?.name === "retry" && (
              <ActionDialog
                title={t("Send the failed messages again?")}
                confirm={t("Send again")}
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/notices/{noticeId}/deliveries/retry", { params }));
                  await finish(t("The messages are on their way again."));
                }}
              >
                <p>{t("Only what did not arrive is sent again.")}</p>
              </ActionDialog>
            )}
            {open?.name === "withdraw" && (
              <ReasonDialog
                title={t("Withdraw this notice?")}
                confirm={t("Withdraw")}
                onClose={close}
                onSave={async (reason) => {
                  await call(
                    api.POST("/notices/{noticeId}/withdraw", { params, body: { reason } }),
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
