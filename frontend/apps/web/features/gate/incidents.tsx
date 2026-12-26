"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, Input, Select, TextArea } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { api, call, type IncidentListItem } from "@/lib/api/client";
import { chosen, optionalText, text } from "@/lib/forms";
import { formatDateTime, localDateTime } from "@/lib/format";
import { say, t } from "@/lib/language";
import { onlyGuard } from "@/lib/navigation";
import { gateGoesOn, useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";

import { ReportIncident } from "./report-incident";
import { incidentKinds } from "./words";

function State({ incident }: { incident: IncidentListItem }) {
  if (incident.status === "closed") return <Badge>{t("Closed")}</Badge>;
  return <Badge attention>{incident.urgent ? t("Urgent") : t("Open")}</Badge>;
}

export function Incidents() {
  const { me, can, may, societyId } = useCurrent();
  const { open, show, close } = useDialogs<{ name: "report" }>();
  const openNew = useOpenNew();
  const incidents = usePages(["incidents", societyId], (cursor) =>
    call(
      api.GET("/societies/{societyId}/incidents", {
        params: { path: { societyId }, query: { cursor } },
      }),
    ),
  );
  return (
    <>
      <PageHeader
        title={t("Incidents")}
        intro={
          can("security.incident.manage")
            ? t("What guards and residents reported.")
            : t(
                "What you reported, and what came of it. Only those who are responsible for security can read it.",
              )
        }
        action={
          // A guard reports from the gate, so that it is known where it happened.
          !onlyGuard(me) &&
          may("security.incident.create") && (
            <Button variant="primary" onClick={() => show({ name: "report" })}>
              {t("Report an incident")}
            </Button>
          )
        }
      />
      <Loaded query={incidents}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("No incidents have been reported.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((incident) => (
                  <li key={incident.id} className="px-4 py-3">
                    <p className="flex flex-wrap items-center gap-x-3">
                      <Link href={`/incidents/${incident.id}`} className="link">
                        {incident.title}
                      </Link>
                      <State incident={incident} />
                    </p>
                    <p className="text-sm text-muted-foreground">{aboutOf(incident)}</p>
                  </li>
                ))}
              </ul>
            )}
            <LoadMore query={incidents} />
          </Panel>
        )}
      </Loaded>
      {open && <ReportIncident onClose={close} onDone={(id) => openNew(`/incidents/${id}`)} />}
    </>
  );
}

const aboutOf = (incident: IncidentListItem) =>
  [
    incidentKinds[incident.category],
    incident.gate_name,
    incident.reported_by,
    formatDateTime(incident.created_at),
  ]
    .filter(Boolean)
    .join(", ");

const sighting = z.object({
  camera_id: chosen(say("Choose a camera.")),
  seen_at: z
    .string()
    .min(1, say("Choose a date and a time."))
    .transform((typed) => new Date(typed).toISOString()),
  note: optionalText(300),
});
const update = z.object({ note: text(2000), status: z.enum(["open", "closed"]) });

export function IncidentDetails({ id }: { id: string }) {
  const { me } = useCurrent();
  const path = { params: { path: { incidentId: id } } };
  const query = useQuery({
    queryKey: ["incident", id],
    queryFn: async () => (await call(api.GET("/incidents/{incidentId}", path))).data,
  });
  const { open, done, show, close, finish } = useDialogs<{ name: "update" | "camera" }>();
  return (
    <Loaded query={query}>
      {(incident) => (
        <>
          <PageHeader
            title={incident.title}
            intro={
              <>
                <State incident={incident} /> {aboutOf(incident)}
              </>
            }
            action={
              incident.can_update &&
              gateGoesOn(me) && (
                <Button variant="primary" onClick={() => show({ name: "update" })}>
                  <Plus aria-hidden />
                  {t("Add a note")}
                </Button>
              )
            }
          />
          <Done message={done} />
          <div className="space-y-10">
            <Panel className="p-6">
              <Prose>{incident.description}</Prose>
            </Panel>
            <Section title={t("What was done")}>
              <Panel>
                {incident.updates.length === 0 ? (
                  <Empty>{t("Nothing has been recorded yet.")}</Empty>
                ) : (
                  <ol className="divide-y divide-border">
                    {incident.updates.map((entry) => (
                      <li key={entry.id} className="space-y-1 px-4 py-3">
                        <p className="text-sm text-muted-foreground">
                          {entry.by}, {formatDateTime(entry.created_at)}
                          {entry.status === "closed" && t(", closed it")}
                        </p>
                        <Prose>{entry.note}</Prose>
                      </li>
                    ))}
                  </ol>
                )}
              </Panel>
            </Section>
            {(incident.seen.length > 0 || incident.cameras.length > 0) && (
              <Section
                title={t("Cameras")}
                action={
                  incident.cameras.length > 0 &&
                  gateGoesOn(me) && (
                    <Button onClick={() => show({ name: "camera" })}>{t("Note a camera")}</Button>
                  )
                }
              >
                <Panel>
                  {incident.seen.length === 0 ? (
                    <Empty>{t("No camera is noted.")}</Empty>
                  ) : (
                    <ul className="divide-y divide-border">
                      {incident.seen.map((entry) => (
                        <li key={entry.id} className="px-4 py-3">
                          <p className="font-medium">
                            {entry.camera_name}, {formatDateTime(entry.seen_at)}
                          </p>
                          {entry.note && <p>{entry.note}</p>}
                          <p className="text-sm text-muted-foreground">
                            {t("Noted by {added_by}", { added_by: entry.added_by })}
                          </p>
                        </li>
                      ))}
                    </ul>
                  )}
                </Panel>
              </Section>
            )}
          </div>
          {open?.name === "camera" && (
            <FormDialog
              title={t("Note a camera")}
              schema={sighting}
              defaults={{
                camera_id: "",
                seen_at: localDateTime(incident.created_at),
                note: "",
              }}
              save={t("Note camera")}
              onClose={close}
              onSave={async (body) => {
                await call(api.POST("/incidents/{incidentId}/cameras", { ...path, body }));
                await finish(t("The camera was noted."));
              }}
            >
              {(form) => (
                <>
                  <p>
                    {t(
                      "Only the camera and the time are kept here. Save the recording in the camera system before it is overwritten.",
                    )}
                  </p>
                  <Select
                    form={form}
                    name="camera_id"
                    label={t("Camera")}
                    empty={t("Choose a camera")}
                    options={incident.cameras.map((camera) => [camera.id, camera.name])}
                  />
                  <Input form={form} name="seen_at" type="datetime-local" label={t("When")} />
                  <Input form={form} name="note" label={t("What it shows (optional)")} />
                </>
              )}
            </FormDialog>
          )}
          {open?.name === "update" && (
            <FormDialog
              title={t("Add a note")}
              schema={update}
              defaults={{ note: "", status: incident.status }}
              save={t("Add note")}
              onClose={close}
              onSave={async (body) => {
                await call(api.POST("/incidents/{incidentId}/updates", { ...path, body }));
                await finish(t("The note was added. Whoever reported this is told."));
              }}
            >
              {(form) => (
                <>
                  <TextArea form={form} name="note" label={t("What was done or found")} rows={4} />
                  <Select
                    form={form}
                    name="status"
                    label={t("Afterwards it is")}
                    options={[
                      ["open", t("Open")],
                      ["closed", t("Closed")],
                    ]}
                  />
                </>
              )}
            </FormDialog>
          )}
        </>
      )}
    </Loaded>
  );
}
