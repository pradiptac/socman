"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { FormDialog, Input, Select, TextArea } from "@/components/forms";
import {
  Badge,
  Button,
  buttonLook,
  Empty,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
} from "@/components/ui";
import { UnitPicker, type PickedUnit } from "@/features/finance/unit-picker";
import { unitChoices, useMyRecord } from "@/features/residents/use-my-record";
import { api, call, type LetterTemplate } from "@/lib/api/client";
import { chosen, optionalText } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { say, t } from "@/lib/language";
import { onlyResident } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";

import { letterStatus } from "./words";

export function useTemplates(wanted = true) {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["letter-templates", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/letter-templates", { params: { path: { societyId } } }),
        )
      ).data,
    enabled: wanted,
  });
}

/** A resident sees the letters they asked for, and the office those of everybody. */
export function Letters() {
  const { societyId, me, can, may } = useCurrent();
  const office = can("society.letter.manage");
  const all = office || !onlyResident(me);
  const [waiting, setWaiting] = useState(false);
  const [asking, setAsking] = useState(false);
  const templates = useTemplates();
  const letters = usePages(["letters", societyId, waiting], (cursor) =>
    call(
      api.GET("/societies/{societyId}/letters", {
        params: { path: { societyId }, query: { cursor, open: waiting } },
      }),
    ),
  );
  const ready = (templates.data ?? []).filter((one) => one.status === "active");
  return (
    <>
      <PageHeader
        title={t("Letters")}
        intro={
          all
            ? t(
                "Letters of the society for a home, such as that nothing is unpaid. Each has a number and a code.",
              )
            : t(
                "Ask the office for a letter about your home. You can print it as soon as it is ready.",
              )
        }
        action={
          <div className="flex flex-wrap gap-3">
            {office && (
              <Link href="/letters/wording" className={buttonLook("secondary")}>
                {t("Wording")}
              </Link>
            )}
            {may("society.letter.request") && ready.length > 0 && (
              <Button variant="primary" onClick={() => setAsking(true)}>
                <Plus aria-hidden />
                {office ? t("Write a letter") : t("Ask for a letter")}
              </Button>
            )}
          </div>
        }
      />
      {templates.data && ready.length === 0 && (
        <div className="mb-6">
          <Notice tone="info">
            {office
              ? t("There is no letter to ask for yet. Write the wording first, and confirm it.")
              : t("The office has not prepared any letter here yet.")}
          </Notice>
        </div>
      )}
      {all && (
        <label className="mb-4 flex min-h-11 w-fit items-center gap-3">
          <input
            type="checkbox"
            className="size-5 accent-primary"
            checked={waiting}
            onChange={(event) => setWaiting(event.target.checked)}
          />
          {t("Only those that wait for an answer")}
        </label>
      )}
      <Loaded query={letters}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {waiting
                  ? t("No letter waits for an answer.")
                  : t("Nobody has asked for a letter yet.")}
              </Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((row) => {
                  const [words, waits] = letterStatus[row.status];
                  return (
                    <li key={row.id} className="px-4 py-3">
                      <p className="flex flex-wrap items-center gap-x-3 gap-y-1">
                        <Link href={`/letters/${row.id}`} className="link font-semibold">
                          {row.title}
                          <span className="sr-only">, {row.unit_code}</span>
                        </Link>
                        <Badge attention={waits}>{words}</Badge>
                      </p>
                      <p className="text-sm text-muted-foreground">
                        {[
                          row.number && t("Number {number}", { number: row.number }),
                          row.unit_code,
                          row.name,
                          t("asked for on {date}", { date: formatDate(row.requested_at) }),
                        ]
                          .filter(Boolean)
                          .join(", ")}
                      </p>
                    </li>
                  );
                })}
              </ul>
            )}
            <LoadMore query={letters} />
          </Panel>
        )}
      </Loaded>
      {asking && <Ask office={office} templates={ready} onClose={() => setAsking(false)} />}
    </>
  );
}

export function Ask({
  office,
  templates,
  about,
  onClose,
}: {
  office: boolean;
  templates: LetterTemplate[];
  /** What is known already, such as work that the office allowed. */
  about?: { unit: PickedUnit; details: string };
  onClose: () => void;
}) {
  const openNew = useOpenNew();
  const mine = useMyRecord();
  const [unit, setUnit] = useState<PickedUnit | null>(about?.unit ?? null);
  const homes = unitChoices(mine.data?.units ?? []);
  if (!office && mine.isPending) return null;
  return (
    <FormDialog
      title={office ? t("Write a letter") : t("Ask for a letter")}
      schema={z.object({
        template_id: chosen(say("Choose a letter.")),
        unit_id: chosen(say("Choose a unit.")),
        name: z.string().trim().max(120, t("This is too long.")),
        details: optionalText(1000),
      })}
      defaults={{
        template_id: templates.length === 1 ? templates[0]!.id : "",
        unit_id: about ? about.unit.id : !office && homes.length === 1 ? homes[0]![0] : "",
        name: "",
        details: about?.details ?? "",
      }}
      save={office ? t("Write a letter") : t("Ask the office")}
      onClose={onClose}
      onSave={async ({ unit_id, ...body }, key) => {
        const { data } = await call(
          api.POST("/units/{unitId}/letters", {
            params: { path: { unitId: unit_id }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        openNew(`/letters/${data.id}`);
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="template_id"
            label={t("Letter")}
            empty={templates.length === 1 ? undefined : t("Choose a letter")}
            options={templates.map((one) => [one.id, one.title])}
          />
          {office ? (
            <UnitPicker
              error={form.formState.errors.unit_id?.message}
              value={unit}
              onChange={(next) => {
                setUnit(next);
                form.setValue("unit_id", next?.id ?? "", { shouldValidate: !!next });
              }}
            />
          ) : (
            !about &&
            homes.length !== 1 && (
              <Select
                form={form}
                name="unit_id"
                label={t("Unit")}
                empty={t("Choose a unit")}
                options={homes}
              />
            )
          )}
          <Input
            form={form}
            name="name"
            label={office ? t("Name of the person") : t("Whom it is about (optional)")}
            hint={office ? undefined : t("Leave it empty if the letter is about you.")}
          />
          <TextArea
            form={form}
            name="details"
            label={t("What it has to say (optional)")}
            hint={t("For example whom it is for, or which work is planned and when.")}
            rows={4}
          />
        </>
      )}
    </FormDialog>
  );
}
