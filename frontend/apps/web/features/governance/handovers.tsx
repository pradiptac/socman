"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { FormDialog, Input } from "@/components/forms";
import { SearchField } from "@/components/search-field";
import { Badge, Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { chosen, text } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useOpenNew } from "@/lib/use-open-new";

import { handoverStatus } from "./words";

/** The list of whoever manages it, and of everybody else those they have a part in. */
export function Handovers() {
  const { societyId, may } = useCurrent();
  const [starting, setStarting] = useState(false);
  const query = useQuery({
    queryKey: ["handovers", societyId],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/handovers", { params: { path: { societyId } } })))
        .data,
  });
  return (
    <>
      <PageHeader
        title={t("Handing over")}
        intro={t(
          "When somebody passes an office on, both look at what is open, and both confirm it.",
        )}
        action={
          may("society.handover.manage") && (
            <Button variant="primary" onClick={() => setStarting(true)}>
              <Plus aria-hidden />
              {t("Start handing over")}
            </Button>
          )
        }
      />
      <Loaded query={query}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("No office was handed over here yet.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((row) => {
                  const [words, waits] = handoverStatus[row.status];
                  return (
                    <li key={row.id} className="px-4 py-3">
                      <p className="flex flex-wrap items-center gap-x-3 gap-y-1">
                        <Link href={`/handovers/${row.id}`} className="link font-semibold">
                          {row.office}
                          <span className="sr-only">
                            {t(", from {from} to {to}", { from: row.from, to: row.to })}
                          </span>
                        </Link>
                        <Badge attention={waits}>{words}</Badge>
                      </p>
                      <p className="text-sm text-muted-foreground">
                        {t("From {from} to {to}, started on {date}", {
                          from: row.from,
                          to: row.to,
                          date: formatDate(row.started_at),
                        })}
                      </p>
                    </li>
                  );
                })}
              </ul>
            )}
          </Panel>
        )}
      </Loaded>
      {starting && <Start onClose={() => setStarting(false)} />}
    </>
  );
}

type Login = { id: string; name: string };

function Start({ onClose }: { onClose: () => void }) {
  const { societyId } = useCurrent();
  const openNew = useOpenNew();
  const [people, setPeople] = useState<{ from: Login | null; to: Login | null }>({
    from: null,
    to: null,
  });
  return (
    <FormDialog
      title={t("Start handing over")}
      schema={z.object({
        office: text(80),
        from: chosen(say("Choose who leaves.")),
        to: chosen(say("Choose who takes over.")),
      })}
      defaults={{ office: "", from: "", to: "" }}
      save={t("Start handing over")}
      onClose={onClose}
      onSave={async (body, key) => {
        const { data } = await call(
          api.POST("/societies/{societyId}/handovers", {
            params: { path: { societyId }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        openNew(`/handovers/${data.id}`);
      }}
    >
      {(form) => {
        const person = (name: "from" | "to", label: string) => (
          <SearchField<Login>
            label={label}
            placeholder={t("Search by name")}
            list={t("People found")}
            another={t("Choose someone else")}
            queryKey={["handover-people", societyId]}
            search={async (search) =>
              (
                await call(
                  api.GET("/societies/{societyId}/handover-people", {
                    params: { path: { societyId }, query: { search } },
                  }),
                )
              ).data
            }
            describe={(one) => [one.name]}
            error={form.formState.errors[name]?.message}
            value={people[name]}
            onChange={(next) => {
              setPeople((now) => ({ ...now, [name]: next }));
              form.setValue(name, next?.id ?? "", { shouldValidate: !!next });
            }}
          />
        );
        return (
          <>
            <Input
              form={form}
              name="office"
              label={t("Office")}
              placeholder={t("Treasurer, for example")}
            />
            {person("from", t("Who leaves"))}
            {person("to", t("Who takes over"))}
            <p>
              {t(
                "Both get a message. Neither of them gains or loses any right by it: you do that under People.",
              )}
            </p>
          </>
        );
      }}
    </FormDialog>
  );
}
