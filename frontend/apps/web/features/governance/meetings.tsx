"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, Input, ReasonDialog, Select, TextArea } from "@/components/forms";
import {
  Button,
  buttonLook,
  Empty,
  Facts,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type Meeting } from "@/lib/api/client";
import { chosen, optionalText, text } from "@/lib/forms";
import { formatDateTime, localDateTime } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";
import { useOpenNew } from "@/lib/use-open-new";

import { useCommittees } from "./committees";
import { DecidedTasks } from "@/features/tasks/decided";

import { Folder } from "./folder";
import { meetingKinds, meetingStatus } from "./words";

export function useMeetings(enabled = true) {
  const { societyId } = useCurrent();
  return usePages(
    ["meetings", societyId],
    (cursor) =>
      call(
        api.GET("/societies/{societyId}/meetings", {
          params: { path: { societyId }, query: { cursor } },
        }),
      ),
    enabled,
  );
}

const lines = z
  .string()
  .transform((value) =>
    value
      .split("\n")
      .map((line) => line.trim())
      .filter(Boolean),
  )
  .refine((items) => items.length <= 50, say("List at most 50 items."))
  .refine(
    (items) => items.every((item) => item.length <= 200),
    say("Keep each item to one short line."),
  );
const details = {
  title: text(200),
  starts_at: chosen(say("Choose a date and time.")).transform((value) =>
    new Date(value).toISOString(),
  ),
  venue: optionalText(200),
  video_url: z
    .string()
    .trim()
    .max(500, say("This is too long."))
    .refine((link) => !link || /^https:\/\/\S+\.\S+$/i.test(link), {
      error: () => t("Copy the whole link. It begins with https://."),
    })
    .transform((link) => link || null),
  agenda: lines,
};
const newMeeting = z
  .object({ kind: z.enum(codesOf(meetingKinds)), committee_id: z.string(), ...details })
  .refine((v) => v.kind !== "committee" || v.committee_id, {
    path: ["committee_id"],
    error: () => t("Choose a committee."),
  });

const videoHint = () =>
  t(
    "Make the meeting in Google Meet, Zoom or another program, and copy its link here. Everybody who sees this meeting can open it.",
  );

export function Meetings() {
  const { may, societyId } = useCurrent();
  const openNew = useOpenNew();
  const meetings = useMeetings();
  const [adding, setAdding] = useState(false);
  const committees = useCommittees(adding);
  return (
    <>
      <PageHeader
        title={t("Meetings")}
        intro={t("General and committee meetings, with their agenda and minutes.")}
        action={
          may("society.committee.manage") && (
            <Button variant="primary" onClick={() => setAdding(true)}>
              <Plus aria-hidden />
              {t("Plan a meeting")}
            </Button>
          )
        }
      />
      <Loaded query={meetings}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("No meetings are recorded yet.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Meeting")}</th>
                    <th scope="col">{t("Date and time")}</th>
                    <th scope="col">{t("Status")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((meeting) => (
                    <tr key={meeting.id}>
                      <td>
                        <Link href={`/meetings/${meeting.id}`} className="link">
                          {meeting.title}
                        </Link>
                        <p className="text-sm text-muted-foreground">
                          {meeting.committee_name ?? meetingKinds[meeting.kind]}
                        </p>
                      </td>
                      <td>{formatDateTime(meeting.starts_at)}</td>
                      <td data-label={t("Status")}>
                        {meetingStatus[meeting.status]}
                        {meeting.has_minutes && t(", with minutes")}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={meetings} words={t("Show earlier meetings")} />
          </Panel>
        )}
      </Loaded>
      {adding && (
        <FormDialog
          title={t("Plan a meeting")}
          schema={newMeeting}
          defaults={{
            kind: "general",
            committee_id: "",
            title: "",
            starts_at: "",
            venue: "",
            video_url: "",
            agenda: "",
          }}
          save={t("Plan meeting")}
          onClose={() => setAdding(false)}
          onSave={async (values, key) => {
            const committee_id = values.kind === "committee" ? values.committee_id : null;
            const { data } = await call(
              api.POST("/societies/{societyId}/meetings", {
                params: { path: { societyId }, header: { "Idempotency-Key": key } },
                body: { ...values, committee_id },
              }),
            );
            openNew(`/meetings/${data.id}`);
          }}
        >
          {(form) => (
            <>
              <Select form={form} name="kind" label={t("Kind")} options={choices(meetingKinds)} />
              {form.watch("kind") === "committee" && (
                <Select
                  form={form}
                  name="committee_id"
                  label={t("Committee")}
                  hint={t("Only committee members and auditors see its meetings.")}
                  empty={t("Choose a committee")}
                  options={(committees.data ?? [])
                    .filter((committee) => committee.status === "active")
                    .map((committee) => [committee.id, committee.name])}
                />
              )}
              <Input form={form} name="title" label={t("Title")} />
              <Input
                form={form}
                name="starts_at"
                type="datetime-local"
                label={t("Date and time")}
              />
              <Input form={form} name="venue" label={t("Place (optional)")} />
              <Input
                form={form}
                name="video_url"
                type="url"
                label={t("Link to a video meeting (optional)")}
                hint={videoHint()}
              />
              <TextArea
                form={form}
                name="agenda"
                label={t("Agenda (optional)")}
                hint={t("One item on each line.")}
                rows={5}
              />
            </>
          )}
        </FormDialog>
      )}
    </>
  );
}

export function MeetingDetails({ id }: { id: string }) {
  const { may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{
    name: "edit" | "cancel" | "minutes";
    meeting: Meeting;
  }>();
  const params = { path: { meetingId: id } };
  const query = useQuery({
    queryKey: ["meeting", id],
    queryFn: async () => (await call(api.GET("/meetings/{meetingId}", { params }))).data,
  });
  const [now] = useState(() => new Date().toISOString());
  return (
    <Loaded query={query}>
      {(meeting) => {
        const planned = meeting.status === "scheduled";
        const mayManage = may("society.committee.manage");
        const [latest, ...older] = meeting.minutes;
        return (
          <>
            <PageHeader
              title={meeting.title}
              intro={meeting.committee_name ?? meetingKinds[meeting.kind]}
              action={
                mayManage && (
                  <div className="flex flex-wrap gap-3">
                    {planned && (
                      <>
                        <Button onClick={() => show({ name: "cancel", meeting })}>
                          {t("Cancel meeting")}
                        </Button>
                        <Button onClick={() => show({ name: "edit", meeting })}>{t("Edit")}</Button>
                      </>
                    )}
                    {meeting.status !== "cancelled" && meeting.starts_at <= now && (
                      <Button
                        variant={latest ? "secondary" : "primary"}
                        onClick={() => show({ name: "minutes", meeting })}
                      >
                        {latest ? t("Correct the minutes") : t("Record minutes")}
                      </Button>
                    )}
                  </div>
                )
              }
            />
            <Done message={done} />
            <div className="space-y-10">
              <Facts
                items={[
                  [t("Date and time"), formatDateTime(meeting.starts_at)],
                  [t("Place"), meeting.venue ?? t("Not set")],
                  [
                    t("Status"),
                    meeting.cancel_reason
                      ? t("Cancelled: {cancel_reason}", { cancel_reason: meeting.cancel_reason })
                      : meetingStatus[meeting.status],
                  ],
                ]}
              />
              {planned && meeting.video_url && (
                <div>
                  <a
                    href={meeting.video_url}
                    target="_blank"
                    rel="noopener noreferrer"
                    className={buttonLook("primary")}
                  >
                    {t("Join by video")}
                  </a>
                  <p className="mt-2 text-sm break-words text-muted-foreground">
                    {t("It opens {site}, outside this application.", {
                      site: new URL(meeting.video_url).hostname,
                    })}
                  </p>
                </div>
              )}
              <Section title={t("Agenda")}>
                {meeting.agenda.length === 0 ? (
                  <p className="text-muted-foreground">{t("No agenda was set.")}</p>
                ) : (
                  <ol className="max-w-prose list-decimal space-y-1 pl-6">
                    {meeting.agenda.map((item, index) => (
                      <li key={index}>{item}</li>
                    ))}
                  </ol>
                )}
              </Section>
              {meeting.kind !== "committee" && <Folder meeting={meeting} />}
              {(latest || !planned) && (
                <Section title={t("Meeting minutes")}>
                  {latest ? (
                    <Panel className="space-y-3 p-6">
                      <p className="text-sm text-muted-foreground">
                        {t("Recorded by {recorded_by} on {recorded_at}{count}", {
                          recorded_by: latest.recorded_by,
                          recorded_at: formatDateTime(latest.recorded_at),
                          count: older.length > 0 && t(". This is a corrected version."),
                        })}
                      </p>
                      <Prose>{latest.body}</Prose>
                    </Panel>
                  ) : (
                    <p className="text-muted-foreground">{t("No minutes were recorded.")}</p>
                  )}
                  {older.length > 0 && (
                    <details className="mt-3">
                      <summary className="cursor-pointer py-2 font-medium text-primary">
                        {t("Earlier versions ({count})", { count: older.length })}
                      </summary>
                      <div className="space-y-3">
                        {older.map((minutes) => (
                          <Panel key={minutes.revision} className="space-y-3 p-6">
                            <p className="text-sm text-muted-foreground">
                              {t("Recorded by {recorded_by} on {recorded_at}", {
                                recorded_by: minutes.recorded_by,
                                recorded_at: formatDateTime(minutes.recorded_at),
                              })}
                            </p>
                            <Prose>{minutes.body}</Prose>
                          </Panel>
                        ))}
                      </div>
                    </details>
                  )}
                </Section>
              )}
              <DecidedTasks kind="meeting" id={id} />
            </div>
            {open?.name === "edit" && (
              <FormDialog
                title={t("Edit meeting")}
                schema={z.object(details)}
                defaults={{
                  title: open.meeting.title,
                  starts_at: localDateTime(open.meeting.starts_at),
                  venue: open.meeting.venue ?? "",
                  video_url: open.meeting.video_url ?? "",
                  agenda: open.meeting.agenda.join("\n"),
                }}
                save={t("Save changes")}
                onClose={close}
                onSave={async (values) => {
                  await call(
                    api.PATCH("/meetings/{meetingId}", {
                      params,
                      body: { ...values, version: open.meeting.version },
                    }),
                  );
                  await finish(t("Changes saved."));
                }}
              >
                {(form) => (
                  <>
                    <Input form={form} name="title" label={t("Title")} />
                    <Input
                      form={form}
                      name="starts_at"
                      type="datetime-local"
                      label={t("Date and time")}
                    />
                    <Input form={form} name="venue" label={t("Place (optional)")} />
                    <Input
                      form={form}
                      name="video_url"
                      type="url"
                      label={t("Link to a video meeting (optional)")}
                      hint={videoHint()}
                    />
                    <TextArea
                      form={form}
                      name="agenda"
                      label={t("Agenda (optional)")}
                      hint={t("One item on each line.")}
                      rows={5}
                    />
                  </>
                )}
              </FormDialog>
            )}
            {open?.name === "cancel" && (
              <ReasonDialog
                title={t("Cancel this meeting?")}
                confirm={t("Cancel meeting")}
                onClose={close}
                onSave={async (reason) => {
                  await call(
                    api.POST("/meetings/{meetingId}/cancel", { params, body: { reason } }),
                  );
                  await finish(t("The meeting was cancelled."));
                }}
              >
                <p>{t("It stays in the list as cancelled, with your reason.")}</p>
              </ReasonDialog>
            )}
            {open?.name === "minutes" && (
              <FormDialog
                title={latest ? t("Correct the minutes") : t("Record minutes")}
                schema={minutesForm}
                defaults={{ body: open.meeting.minutes[0]?.body ?? "" }}
                save={t("Save minutes")}
                onClose={close}
                onSave={async (body) => {
                  await call(api.POST("/meetings/{meetingId}/minutes", { params, body }));
                  await finish(t("The minutes were saved."));
                }}
              >
                {(form) => (
                  <TextArea
                    form={form}
                    name="body"
                    label={t("Meeting minutes")}
                    hint={
                      latest
                        ? t("The earlier version stays readable.")
                        : t("The meeting then counts as held.")
                    }
                    rows={12}
                  />
                )}
              </FormDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}

const minutesForm = z.object({ body: text(20000) });
