"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, buttonLook, Empty, Loaded, Panel, Section } from "@/components/ui";
import { UnitPicker, type PickedUnit } from "@/features/finance/unit-picker";
import { api, call, type Meeting, type MeetingFolder } from "@/lib/api/client";
import { chosen, text } from "@/lib/forms";
import { formatDateTime } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { cameAs } from "./words";

export const useFolder = (id: string) =>
  useQuery({
    queryKey: ["meeting-folder", id],
    queryFn: async () =>
      (await call(api.GET("/meetings/{meetingId}/folder", { params: { path: { meetingId: id } } })))
        .data,
  });

/** What belongs to a general meeting: the papers that owners get, and who came. */
export function Folder({ meeting }: { meeting: Meeting }) {
  const query = useFolder(meeting.id);
  return (
    <Loaded query={query}>
      {(folder) => (
        <div className="space-y-10 empty:hidden">
          {(folder.papers || (folder.can_prepare && meeting.status !== "cancelled")) && (
            <PapersState meeting={meeting} folder={folder} />
          )}
          {folder.attendance && <WhoCame meeting={meeting} folder={folder} />}
        </div>
      )}
    </Loaded>
  );
}

function PapersState({ meeting, folder }: { meeting: Meeting; folder: MeetingFolder }) {
  const { me } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<
    { name: "prepare" } | { name: "share"; at: string }
  >();
  const params = { path: { meetingId: meeting.id } };
  const { papers } = folder;
  const acts = folder.can_prepare && !me.context.read_only && !papers?.shared_at;
  return (
    <Section title={t("Papers for the owners")}>
      <Done message={done} />
      <Panel className="space-y-4 p-4">
        {papers ? (
          <p className="flex flex-wrap items-center gap-x-3 gap-y-1">
            {papers.shared_at ? (
              <Badge>{t("The owners have them")}</Badge>
            ) : (
              <Badge attention>{t("Only the office sees them")}</Badge>
            )}
            <span className="text-sm text-muted-foreground">
              {t("Put together by {name} on {when}", {
                name: papers.prepared_by,
                when: formatDateTime(papers.prepared_at),
              })}
            </span>
          </p>
        ) : (
          <p>
            {t(
              "The accounts of a year, the budget and the resolutions since then, together with the agenda. You check them before the owners get them.",
            )}
          </p>
        )}
        <div className="flex flex-wrap gap-3">
          {papers && (
            <Link href={`/meetings/${meeting.id}/papers`} className={buttonLook("secondary")}>
              {t("Read the papers")}
            </Link>
          )}
          {acts && (
            <Button onClick={() => show({ name: "prepare" })}>
              {papers ? t("Put them together again") : t("Put the papers together")}
            </Button>
          )}
          {acts && papers && meeting.status !== "cancelled" && (
            <Button
              variant="primary"
              onClick={() => show({ name: "share", at: papers.prepared_at })}
            >
              {t("Give them to the owners")}
            </Button>
          )}
        </div>
      </Panel>
      {open?.name === "prepare" && (
        <Prepare
          id={meeting.id}
          onClose={close}
          onDone={() => finish(t("The papers are together. Read them before you give them out."))}
        />
      )}
      {open?.name === "share" && (
        <ActionDialog
          title={t("Give the papers to the owners?")}
          confirm={t("Give them to the owners")}
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/meetings/{meetingId}/papers/share", {
                params,
                body: { prepared_at: open.at },
              }),
            );
            await finish(t("The owners were told that the papers are there."));
          }}
        >
          <p>
            {t(
              "Every owner can then read and print them. They no longer change, even when the accounts do. Accounts stand in them with their own names, so look whether one names a person.",
            )}
          </p>
        </ActionDialog>
      )}
    </Section>
  );
}

function Prepare({
  id,
  onClose,
  onDone,
}: {
  id: string;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  const { societyId } = useCurrent();
  const books = useQuery({
    queryKey: ["books", societyId, null],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/books", { params: { path: { societyId } } })))
        .data[0] ?? null,
  });
  if (books.isPending) return null;
  const years = [...(books.data?.years ?? [])].sort((a, b) =>
    b.starts_on.localeCompare(a.starts_on),
  );
  const today = new Date().toISOString().slice(0, 10);
  // At the annual meeting one looks back at the year that is over, and ahead at the one that runs.
  const over = years.find((year) => year.ends_on < today) ?? years[0];
  const options = years.map((year): [string, string] => [year.id, year.name]);
  return (
    <FormDialog
      title={t("Put the papers together")}
      schema={z.object({
        year_id: chosen(say("Choose a year.")),
        budget_year_id: chosen(say("Choose a year.")),
      })}
      defaults={{ year_id: over?.id ?? "", budget_year_id: years[0]?.id ?? "" }}
      save={t("Put the papers together")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/meetings/{meetingId}/papers", { params: { path: { meetingId: id } }, body }),
        );
        await onDone();
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="year_id"
            label={t("Accounts of the year")}
            hint={t("Close the year first if you can, so that its accounts are final.")}
            options={options}
          />
          <Select
            form={form}
            name="budget_year_id"
            label={t("Budget of the year")}
            options={options}
          />
        </>
      )}
    </FormDialog>
  );
}

function WhoCame({ meeting, folder }: { meeting: Meeting; folder: MeetingFolder }) {
  const { me } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<
    { name: "note" } | { name: "remove"; unit: string; code: string }
  >();
  const params = { path: { meetingId: meeting.id } };
  const { came, homes, people } = folder.attendance!;
  const acts = folder.can_note && !me.context.read_only && meeting.status !== "cancelled";
  if (came === 0 && !acts) return null;
  return (
    <Section
      title={t("Who came")}
      action={acts && <Button onClick={() => show({ name: "note" })}>{t("Note who came")}</Button>}
    >
      <Done message={done} />
      <p className="mb-1 text-lg font-semibold">
        {t("{came} of {homes} homes", { came: String(came), homes: String(homes) })}
      </p>
      <p className="mb-4 max-w-prose text-sm text-muted-foreground">
        {t("This is only a count. Whether enough homes came, the bylaws of your society say.")}
      </p>
      {people && (
        <Panel>
          {people.length === 0 ? (
            <Empty>{t("Nobody is noted yet.")}</Empty>
          ) : (
            <ul className="divide-y divide-border">
              {people.map((one) => (
                <li
                  key={one.unit_id}
                  className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 px-4 py-2"
                >
                  <p>
                    <strong>{one.unit_code}</strong> {one.name}
                    <span className="text-sm text-muted-foreground">, {cameAs[one.came_as]}</span>
                  </p>
                  {acts && (
                    <Button
                      variant="quiet"
                      onClick={() =>
                        show({ name: "remove", unit: one.unit_id, code: one.unit_code })
                      }
                    >
                      {t("Remove")}
                      <span className="sr-only"> {one.unit_code}</span>
                    </Button>
                  )}
                </li>
              ))}
            </ul>
          )}
        </Panel>
      )}
      {open?.name === "note" && (
        <Note
          onClose={close}
          onSave={async (body, code) => {
            await call(api.PUT("/meetings/{meetingId}/attendance", { params, body }));
            await finish(t("{home} is noted.", { home: code }));
          }}
        />
      )}
      {open?.name === "remove" && (
        <ActionDialog
          title={t("Remove {home} from the list?", { home: open.code })}
          confirm={t("Remove")}
          tone="danger"
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/meetings/{meetingId}/attendance/remove", {
                params,
                body: { unit_id: open.unit },
              }),
            );
            await finish(t("{home} no longer counts as present.", { home: open.code }));
          }}
        >
          <p>{t("Do this only to correct a mistake.")}</p>
        </ActionDialog>
      )}
    </Section>
  );
}

function Note({
  onClose,
  onSave,
}: {
  onClose: () => void;
  onSave: (
    body: { unit_id: string; name: string; came_as: "owner" | "representative" },
    code: string,
  ) => Promise<void>;
}) {
  const [unit, setUnit] = useState<PickedUnit | null>(null);
  return (
    <FormDialog
      title={t("Note who came")}
      schema={z.object({
        unit_id: chosen(say("Choose a unit.")),
        name: text(120),
        came_as: z.enum(["owner", "representative"]),
      })}
      defaults={{ unit_id: "", name: "", came_as: "owner" }}
      save={t("Save")}
      onClose={onClose}
      onSave={(body) => onSave(body, unit?.code ?? "")}
    >
      {(form) => (
        <>
          <UnitPicker
            error={form.formState.errors.unit_id?.message}
            value={unit}
            onChange={(next) => {
              setUnit(next);
              form.setValue("unit_id", next?.id ?? "", { shouldValidate: !!next });
              // Most homes have one owner, who is the one to come.
              if (next?.owner_names && !next.owner_names.includes(","))
                form.setValue("name", next.owner_names);
            }}
          />
          <Input form={form} name="name" label={t("Who came for this home")} />
          <Select
            form={form}
            name="came_as"
            label={t("Came as")}
            hint={t("One person counts for each home. Entering a home again replaces it.")}
            options={[
              ["owner", cameAs.owner],
              ["representative", cameAs.representative],
            ]}
          />
        </>
      )}
    </FormDialog>
  );
}
