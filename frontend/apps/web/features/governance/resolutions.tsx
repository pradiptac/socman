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
  Select,
  TextArea,
  type Form,
} from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { api, call, type Resolution } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { formatDate, formatDateTime } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";
import { useOpenNew } from "@/lib/use-open-new";

import { DecidedTasks } from "@/features/tasks/decided";

import { useMeetings } from "./meetings";
import { resolutionStatus } from "./words";

const draft = z.object({
  title: text(200),
  body: text(20000),
  meeting_id: z.string().transform((value) => value || null),
});

function DraftFields({ form }: { form: Form<z.input<typeof draft>> }) {
  const meetings = useMeetings();
  return (
    <>
      <Input form={form} name="title" label={t("Title")} />
      <TextArea form={form} name="body" label={t("Text of the resolution")} rows={8} />
      <Select
        form={form}
        name="meeting_id"
        label={t("Decided at (optional)")}
        empty={t("No meeting")}
        options={(meetings.data ?? []).map((meeting) => [
          meeting.id,
          `${meeting.title}, ${formatDate(meeting.starts_at)}`,
        ])}
      />
    </>
  );
}

const numbered = (r: { number: number | null; title: string }) =>
  r.number === null ? r.title : `${r.number}. ${r.title}`;

export function Resolutions() {
  const { may, can, societyId } = useCurrent();
  const openNew = useOpenNew();
  const [adding, setAdding] = useState(false);
  const inside = can("society.committee.participate");
  const resolutions = usePages(["resolutions", societyId], (cursor) =>
    call(
      api.GET("/societies/{societyId}/resolutions", {
        params: { path: { societyId }, query: { cursor } },
      }),
    ),
  );
  return (
    <>
      <PageHeader
        title={t("Resolutions")}
        intro={
          inside
            ? t("Decisions of the society. Residents see one once it is approved and published.")
            : t("Decisions of the society, each with its number.")
        }
        action={
          may("society.committee.manage") && (
            <Button variant="primary" onClick={() => setAdding(true)}>
              {t("Draft a resolution")}
            </Button>
          )
        }
      />
      <Loaded query={resolutions}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {t("No resolutions {value} yet.", {
                  value: inside ? t("are recorded") : t("were published"),
                })}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Resolution")}</th>
                    <th scope="col">{t("Approved")}</th>
                    {inside && <th scope="col">{t("Status")}</th>}
                  </tr>
                </thead>
                <tbody>
                  {rows.map((resolution) => (
                    <tr key={resolution.id}>
                      <td>
                        <Link href={`/resolutions/${resolution.id}`} className="link">
                          {numbered(resolution)}
                        </Link>
                      </td>
                      <td data-label={t("Approved")}>
                        {resolution.approved_at ? formatDate(resolution.approved_at) : t("Not yet")}
                      </td>
                      {inside && (
                        <td data-label={t("Status")}>
                          {resolution.status === "in_review" ? (
                            <Badge attention>{resolutionStatus.in_review}</Badge>
                          ) : (
                            resolutionStatus[resolution.status]
                          )}
                        </td>
                      )}
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={resolutions} words={t("Show earlier resolutions")} />
          </Panel>
        )}
      </Loaded>
      {adding && (
        <FormDialog
          title={t("Draft a resolution")}
          schema={draft}
          defaults={{ title: "", body: "", meeting_id: "" }}
          save={t("Save draft")}
          onClose={() => setAdding(false)}
          onSave={async (body, key) => {
            const { data } = await call(
              api.POST("/societies/{societyId}/resolutions", {
                params: { path: { societyId }, header: { "Idempotency-Key": key } },
                body,
              }),
            );
            openNew(`/resolutions/${data.id}`);
          }}
        >
          {(form) => <DraftFields form={form} />}
        </FormDialog>
      )}
    </>
  );
}

type Step = "edit" | "submit" | "approve" | "reject" | "publish" | "withdraw";

export function ResolutionDetails({ id }: { id: string }) {
  const { may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: Step; resolution: Resolution }>();
  const params = { path: { resolutionId: id } };
  const query = useQuery({
    queryKey: ["resolution", id],
    queryFn: async () => (await call(api.GET("/resolutions/{resolutionId}", { params }))).data,
  });
  return (
    <Loaded query={query}>
      {(resolution) => {
        const { status, decisions } = resolution;
        const waiting = decisions.find((decision) => decision.status === "pending");
        const mayManage = may("society.committee.manage");
        const mayDecide = may("society.resolution.approve") && status === "in_review";
        const steps: [Step, string, boolean][] = [
          ["withdraw", t("Withdraw"), mayManage && (status === "draft" || status === "in_review")],
          ["edit", t("Edit"), mayManage && status === "draft"],
          ["submit", t("Ask for approval"), mayManage && status === "draft"],
          ["reject", t("Send back"), mayDecide && !waiting?.requested_by_you],
          ["approve", t("Approve"), mayDecide && !waiting?.requested_by_you],
          ["publish", t("Publish"), mayManage && status === "approved"],
        ];
        const main = ["submit", "approve", "publish"];
        return (
          <>
            <PageHeader
              title={numbered(resolution)}
              action={
                <div className="flex flex-wrap gap-3">
                  {steps
                    .filter(([, , shown]) => shown)
                    .map(([name, words]) => (
                      <Button
                        key={name}
                        variant={main.includes(name) ? "primary" : "secondary"}
                        onClick={() => show({ name, resolution })}
                      >
                        {words}
                      </Button>
                    ))}
                </div>
              }
            />
            <Done message={done} />
            <div className="space-y-10">
              {mayDecide && waiting?.requested_by_you && (
                <Notice tone="warning">
                  {t("You asked for this approval, so someone else has to decide.")}
                </Notice>
              )}
              <Panel className="space-y-4 p-6">
                <p>
                  <Badge attention={status === "in_review"}>{resolutionStatus[status]}</Badge>
                  {resolution.published_at && (
                    <span className="ml-3 text-sm text-muted-foreground">
                      {formatDate(resolution.published_at)}
                    </span>
                  )}
                </p>
                <Prose>{resolution.body}</Prose>
                {resolution.meeting_id && (
                  <p>
                    {tx(
                      "Decided at <1>{meeting_title}</1>",
                      { meeting_title: resolution.meeting_title },
                      {
                        1: (inner) => (
                          <Link href={`/meetings/${resolution.meeting_id}`} className="link">
                            {inner}
                          </Link>
                        ),
                      },
                    )}
                  </p>
                )}
              </Panel>
              {decisions.length > 0 && (
                <Section title={t("Approval")}>
                  <ul className="space-y-2">
                    {decisions.map((decision) => (
                      <li key={decision.requested_at}>
                        {decision.status === "pending" &&
                          t("{requested_by} asked for approval on {requested_at}.", {
                            requested_by: decision.requested_by,
                            requested_at: formatDateTime(decision.requested_at),
                          })}
                        {decision.status === "approved" &&
                          t(
                            "{decided_by} approved it on {decided_at}, as {requested_by} had asked.",
                            {
                              decided_by: decision.decided_by,
                              decided_at: formatDateTime(decision.decided_at!),
                              requested_by: decision.requested_by,
                            },
                          )}
                        {decision.status === "rejected" &&
                          t("{decided_by} sent it back on {decided_at}: {reason}", {
                            decided_by: decision.decided_by,
                            decided_at: formatDateTime(decision.decided_at!),
                            reason: decision.reason,
                          })}
                        {decision.status === "withdrawn" &&
                          t("{decided_by} withdrew it on {decided_at}.", {
                            decided_by: decision.decided_by,
                            decided_at: formatDateTime(decision.decided_at!),
                          })}
                      </li>
                    ))}
                  </ul>
                </Section>
              )}
              <DecidedTasks kind="resolution" id={id} />
            </div>

            {open?.name === "edit" && (
              <FormDialog
                title={t("Edit resolution")}
                schema={draft}
                defaults={{
                  title: open.resolution.title,
                  body: open.resolution.body,
                  meeting_id: open.resolution.meeting_id ?? "",
                }}
                save={t("Save changes")}
                onClose={close}
                onSave={async (values) => {
                  await call(
                    api.PATCH("/resolutions/{resolutionId}", {
                      params,
                      body: { ...values, version: open.resolution.version },
                    }),
                  );
                  await finish(t("Changes saved."));
                }}
              >
                {(form) => <DraftFields form={form} />}
              </FormDialog>
            )}
            {open?.name === "submit" && (
              <ActionDialog
                title={t("Ask for approval?")}
                confirm={t("Ask for approval")}
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/resolutions/{resolutionId}/submit", { params }));
                  await finish(t("The resolution now waits for approval."));
                }}
              >
                <p>
                  {t(
                    "Someone else who may approve resolutions has to decide. The text cannot change while it waits.",
                  )}
                </p>
              </ActionDialog>
            )}
            {open?.name === "approve" && (
              <ActionDialog
                title={t("Approve this resolution?")}
                confirm={t("Approve")}
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/resolutions/{resolutionId}/approve", { params }));
                  await finish(t("The resolution was approved."));
                }}
              >
                <p>{t("It gets the next number. Its text is final from then on.")}</p>
              </ActionDialog>
            )}
            {open?.name === "reject" && (
              <ReasonDialog
                title={t("Send this resolution back?")}
                confirm={t("Send back")}
                onClose={close}
                onSave={async (reason) => {
                  await call(
                    api.POST("/resolutions/{resolutionId}/reject", { params, body: { reason } }),
                  );
                  await finish(t("The resolution is a draft again."));
                }}
              >
                <p>{t("It becomes a draft again, so that it can be changed.")}</p>
              </ReasonDialog>
            )}
            {open?.name === "publish" && (
              <ActionDialog
                title={t("Publish this resolution?")}
                confirm={t("Publish")}
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/resolutions/{resolutionId}/publish", { params }));
                  await finish(t("The resolution was published."));
                }}
              >
                <p>{t("All residents can read it from now on. This cannot be undone.")}</p>
              </ActionDialog>
            )}
            {open?.name === "withdraw" && (
              <ActionDialog
                title={t("Withdraw this resolution?")}
                confirm={t("Withdraw")}
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/resolutions/{resolutionId}/withdraw", { params }));
                  await finish(t("The resolution was withdrawn."));
                }}
              >
                <p>{t("It stays in the records, but nobody can change or approve it any more.")}</p>
              </ActionDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}
