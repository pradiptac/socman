"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { z } from "zod";

import { Done, FormDialog, Input, Select } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { atTime } from "@/features/gate/words";
import { unitChoices, useMyRecord } from "@/features/residents/use-my-record";
import { api, call, type EmergencyListItem, type SafetySettings } from "@/lib/api/client";
import { optionalText } from "@/lib/forms";
import { t, tx } from "@/lib/language";
import { gateGoesOn, useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { Children } from "./children";
import { SettingsDialog } from "./settings";
import { alarmKinds, dial, placeOf } from "./words";

type Kind = EmergencyListItem["kind"];

export function useSafetySettings() {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["safety-settings", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/safety-settings", { params: { path: { societyId } } }),
        )
      ).data,
  });
}

export function Numbers({ numbers }: Pick<SafetySettings, "numbers">) {
  if (numbers.length === 0) return null;
  return (
    <ul className="flex flex-wrap gap-3">
      {numbers.map((n) => (
        <li key={n.name + n.phone}>
          <a
            href={dial(n.phone)}
            className="flex min-h-14 items-center gap-3 rounded-xl border-2 border-destructive bg-card px-4 text-destructive"
          >
            <span className="text-2xl font-bold">{n.phone}</span>
            <span className="font-medium">{n.name}</span>
          </a>
        </li>
      ))}
    </ul>
  );
}

export function Safety() {
  const { me, can, may, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<
    { name: "raise"; kind: Kind } | { name: "settings"; now: SafetySettings }
  >();
  const settings = useSafetySettings();
  const alarms = usePages(["emergencies", societyId], (cursor) =>
    call(
      api.GET("/societies/{societyId}/emergencies", {
        params: { path: { societyId }, query: { cursor } },
      }),
    ),
  );
  const inCharge = can("security.settings.manage");
  const raises = may("security.emergency.raise") && gateGoesOn(me);
  return (
    <>
      <PageHeader
        title={t("Safety")}
        action={
          may("security.settings.manage") &&
          settings.data && (
            <Button onClick={() => show({ name: "settings", now: settings.data })}>
              {t("Change numbers and rules")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <div className="space-y-10">
        <Section title={t("In an emergency")}>
          <div className="space-y-4">
            <p className="max-w-prose">
              {t(
                "Is somebody in danger? First call for help yourself. An alarm here reaches the guards on duty and the supervisor. It does not call the police, the fire brigade or an ambulance.",
              )}
            </p>
            <Loaded query={settings}>{({ numbers }) => <Numbers numbers={numbers} />}</Loaded>
            {raises && (
              <Panel className="space-y-3 p-4 sm:p-6">
                <h3 className="text-lg font-semibold">{t("Raise an alarm")}</h3>
                <div className="grid gap-3 sm:grid-cols-2">
                  {(Object.keys(alarmKinds) as Kind[]).map((kind) => (
                    <Button
                      key={kind}
                      variant="danger"
                      className="min-h-14 text-lg"
                      onClick={() => show({ name: "raise", kind })}
                    >
                      {alarmKinds[kind]}
                    </Button>
                  ))}
                </div>
                {can("resident.self.view") && (
                  <p className="text-sm text-muted-foreground">
                    {tx(
                      "The others in your home are not told by us. Your emergency contacts are, if you asked for it under <1>your details</1>.",
                      {},
                      {
                        1: (inner) => (
                          <Link href="/my-details" className="link">
                            {inner}
                          </Link>
                        ),
                      },
                    )}
                  </p>
                )}
              </Panel>
            )}
          </div>
        </Section>

        {can("security.child_alert.manage") && <Children />}

        <Section title={inCharge ? t("Alarms") : t("Your alarms")}>
          <Loaded query={alarms}>
            {(rows) => (
              <Panel>
                {rows.length === 0 ? (
                  <Empty>{t("There has been no alarm.")}</Empty>
                ) : (
                  <ul className="divide-y divide-border">
                    {rows.map((alarm) => (
                      <li key={alarm.id} className="px-4 py-3">
                        <p className="flex flex-wrap items-center gap-x-3">
                          <Link href={`/emergencies/${alarm.id}`} className="link">
                            {alarmKinds[alarm.kind]}
                          </Link>
                          {!alarm.closed_at && <Badge attention>{t("Not ended yet")}</Badge>}
                        </p>
                        <p className="text-sm text-muted-foreground">
                          {placeOf(alarm)}, {alarm.raised_by}, {atTime(alarm.raised_at)}
                        </p>
                      </li>
                    ))}
                  </ul>
                )}
                <LoadMore query={alarms} />
              </Panel>
            )}
          </Loaded>
        </Section>
        {inCharge && settings.data && (
          <p className="text-muted-foreground">
            {settings.data.long_stay_hours
              ? t(
                  "A visitor counts as staying too long after {value}. Those who stay the night do not.",
                  {
                    value:
                      settings.data.long_stay_hours === 1
                        ? t("1 hour")
                        : t("{long_stay_hours} hours", {
                            long_stay_hours: settings.data.long_stay_hours,
                          }),
                  },
                )
              : t("Nobody is told of visitors who stay long.")}
          </p>
        )}
      </div>
      {open?.name === "raise" && <Raise kind={open.kind} onClose={close} />}
      {open?.name === "settings" && (
        <SettingsDialog now={open.now} onClose={close} onDone={finish} />
      )}
    </>
  );
}

const alarm = z
  .object({ unit_id: z.string(), place: optionalText(200) })
  .refine((v) => v.unit_id || v.place, {
    path: ["place"],
    error: () => t("Say where help has to go."),
  });

function Raise({ kind, onClose }: { kind: Kind; onClose: () => void }) {
  const router = useRouter();
  const { can, societyId } = useCurrent();
  const mine = useMyRecord();
  const units = unitChoices(mine.data?.units ?? []);
  if (can("resident.self.view") && !mine.data && !mine.error) return null;
  return (
    <FormDialog
      title={alarmKinds[kind]}
      schema={alarm}
      defaults={{ unit_id: units[0]?.[0] ?? "", place: "" }}
      save={t("Raise the alarm")}
      tone="danger"
      onClose={onClose}
      onSave={async ({ unit_id, place }) => {
        const { data } = await call(
          api.POST("/societies/{societyId}/emergencies", {
            params: { path: { societyId } },
            body: { kind, unit_id: unit_id || null, place },
          }),
        );
        router.push(`/emergencies/${data.id}`);
      }}
    >
      {(form) => (
        <>
          {units.length > 0 && (
            <Select
              form={form}
              name="unit_id"
              label={t("Where")}
              options={[...units, ["", t("Somewhere else")]]}
            />
          )}
          <Input
            form={form}
            name="place"
            label={
              form.watch("unit_id") ? t("More about the place (optional)") : t("Where exactly")
            }
            hint={t("Such as “Lift of block B” or “Behind the pool”.")}
          />
          <Notice tone="warning">
            {t("This does not call the police, the fire brigade or an ambulance.")}
          </Notice>
        </>
      )}
    </FormDialog>
  );
}
