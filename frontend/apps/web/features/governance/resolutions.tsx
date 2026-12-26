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
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";
import { useOpenNew } from "@/lib/use-open-new";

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
      <Input form={form} name="title" label="Title" />
      <TextArea form={form} name="body" label="Text of the resolution" rows={8} />
      <Select
        form={form}
        name="meeting_id"
        label="Decided at (optional)"
        empty="No meeting"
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
        title="Resolutions"
        intro={
          inside
            ? "Decisions of the society. Residents see one once it is approved and published."
            : "Decisions of the society, each with its number."
        }
        action={
          may("society.committee.manage") && (
            <Button variant="primary" onClick={() => setAdding(true)}>
              Draft a resolution
            </Button>
          )
        }
      />
      <Loaded query={resolutions}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>No resolutions {inside ? "are recorded" : "were published"} yet.</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Resolution</th>
                    <th scope="col">Approved</th>
                    {inside && <th scope="col">Status</th>}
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
                      <td data-label="Approved">
                        {resolution.approved_at ? formatDate(resolution.approved_at) : "Not yet"}
                      </td>
                      {inside && (
                        <td data-label="Status">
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
            <LoadMore query={resolutions} words="Show earlier resolutions" />
          </Panel>
        )}
      </Loaded>
      {adding && (
        <FormDialog
          title="Draft a resolution"
          schema={draft}
          defaults={{ title: "", body: "", meeting_id: "" }}
          save="Save draft"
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
          ["withdraw", "Withdraw", mayManage && (status === "draft" || status === "in_review")],
          ["edit", "Edit", mayManage && status === "draft"],
          ["submit", "Ask for approval", mayManage && status === "draft"],
          ["reject", "Send back", mayDecide && !waiting?.requested_by_you],
          ["approve", "Approve", mayDecide && !waiting?.requested_by_you],
          ["publish", "Publish", mayManage && status === "approved"],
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
                  You asked for this approval, so someone else has to decide.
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
                    Decided at{" "}
                    <Link href={`/meetings/${resolution.meeting_id}`} className="link">
                      {resolution.meeting_title}
                    </Link>
                  </p>
                )}
              </Panel>
              {decisions.length > 0 && (
                <Section title="Approval">
                  <ul className="space-y-2">
                    {decisions.map((decision) => (
                      <li key={decision.requested_at}>
                        {decision.status === "pending" &&
                          `${decision.requested_by} asked for approval on ${formatDateTime(decision.requested_at)}.`}
                        {decision.status === "approved" &&
                          `${decision.decided_by} approved it on ${formatDateTime(decision.decided_at!)}, as ${decision.requested_by} had asked.`}
                        {decision.status === "rejected" &&
                          `${decision.decided_by} sent it back on ${formatDateTime(decision.decided_at!)}: ${decision.reason}`}
                        {decision.status === "withdrawn" &&
                          `${decision.decided_by} withdrew it on ${formatDateTime(decision.decided_at!)}.`}
                      </li>
                    ))}
                  </ul>
                </Section>
              )}
            </div>

            {open?.name === "edit" && (
              <FormDialog
                title="Edit resolution"
                schema={draft}
                defaults={{
                  title: open.resolution.title,
                  body: open.resolution.body,
                  meeting_id: open.resolution.meeting_id ?? "",
                }}
                save="Save changes"
                onClose={close}
                onSave={async (values) => {
                  await call(
                    api.PATCH("/resolutions/{resolutionId}", {
                      params,
                      body: { ...values, version: open.resolution.version },
                    }),
                  );
                  await finish("Changes saved.");
                }}
              >
                {(form) => <DraftFields form={form} />}
              </FormDialog>
            )}
            {open?.name === "submit" && (
              <ActionDialog
                title="Ask for approval?"
                confirm="Ask for approval"
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/resolutions/{resolutionId}/submit", { params }));
                  await finish("The resolution now waits for approval.");
                }}
              >
                <p>
                  Someone else who may approve resolutions has to decide. The text cannot change
                  while it waits.
                </p>
              </ActionDialog>
            )}
            {open?.name === "approve" && (
              <ActionDialog
                title="Approve this resolution?"
                confirm="Approve"
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/resolutions/{resolutionId}/approve", { params }));
                  await finish("The resolution was approved.");
                }}
              >
                <p>It gets the next number. Its text is final from then on.</p>
              </ActionDialog>
            )}
            {open?.name === "reject" && (
              <ReasonDialog
                title="Send this resolution back?"
                confirm="Send back"
                onClose={close}
                onSave={async (reason) => {
                  await call(
                    api.POST("/resolutions/{resolutionId}/reject", { params, body: { reason } }),
                  );
                  await finish("The resolution is a draft again.");
                }}
              >
                <p>It becomes a draft again, so that it can be changed.</p>
              </ReasonDialog>
            )}
            {open?.name === "publish" && (
              <ActionDialog
                title="Publish this resolution?"
                confirm="Publish"
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/resolutions/{resolutionId}/publish", { params }));
                  await finish("The resolution was published.");
                }}
              >
                <p>All residents can read it from now on. This cannot be undone.</p>
              </ActionDialog>
            )}
            {open?.name === "withdraw" && (
              <ActionDialog
                title="Withdraw this resolution?"
                confirm="Withdraw"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/resolutions/{resolutionId}/withdraw", { params }));
                  await finish("The resolution was withdrawn.");
                }}
              >
                <p>It stays in the records, but nobody can change or approve it any more.</p>
              </ActionDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}
