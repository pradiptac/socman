"use client";

import { z } from "zod";

import { FormDialog, Input, Select, TextArea, Tick } from "@/components/forms";
import { purposes } from "@/features/gate/words";
import { choices, codesOf } from "@/features/property/words";
import { unitChoices, useMyRecord } from "@/features/residents/use-my-record";
import { api, call, type GateCode, type NewVisitorPass } from "@/lib/api/client";
import { chosen, day, headcount, optionalText, text } from "@/lib/forms";
import { nameList } from "@/features/works/names";
import { today } from "@/lib/format";
import { say, t } from "@/lib/language";

import { toMinutes, weekdays, whenOf } from "./schedule";

const invitation = z
  .object({
    unit_id: chosen(say("Choose a unit.")),
    visitor_name: text(120),
    purpose: z.enum(codesOf(purposes)),
    party_size: headcount,
    people: nameList(50),
    often: z.enum(["once", "several"]),
    first_day: day,
    last_day: z.string(),
    weekdays: z.array(z.string()),
    hours: z.enum(["all", "some"]),
    from: z.string(),
    until: z.string(),
    overnight: z.boolean(),
    daily_code: z.boolean(),
    registration: optionalText(20),
    phone: optionalText(30),
  })
  .superRefine((v, context) => {
    const miss = (path: string, message: string) =>
      context.addIssue({ code: "custom", path: [path], message });
    if (v.often === "several" && !v.last_day) miss("last_day", t("Choose a date."));
    if (v.hours === "some" && !v.from) miss("from", t("Choose a time."));
    if (v.hours === "some" && !v.until) miss("until", t("Choose a time."));
  });

export type Invited = { id: string; name: string; when: string; code: GateCode };

export function InviteDialog({
  onClose,
  onDone,
}: {
  onClose: () => void;
  onDone: (invited: Invited) => unknown;
}) {
  const mine = useMyRecord();
  const units = unitChoices(mine.data?.units ?? []);
  if (!mine.data) return null;
  return (
    <FormDialog
      title={t("Invite a visitor")}
      schema={invitation}
      defaults={{
        unit_id: units.length === 1 ? units[0]![0] : "",
        visitor_name: "",
        purpose: "guest",
        party_size: "1",
        people: "",
        often: "once",
        first_day: today(),
        last_day: "",
        weekdays: [],
        hours: "all",
        from: "09:00",
        until: "18:00",
        overnight: false,
        daily_code: false,
        registration: "",
        phone: "",
      }}
      save={t("Make a code")}
      onClose={onClose}
      onSave={async ({ unit_id, often, hours, from, until, ...v }) => {
        const several = often === "several";
        const body: NewVisitorPass = {
          visitor_name: v.visitor_name,
          purpose: v.purpose,
          party_size: v.people.length || v.party_size,
          people: v.people.length > 0 ? v.people : null,
          registration: v.registration,
          phone: v.phone,
          single_use: !several,
          overnight: v.overnight,
          daily_code: several && v.daily_code,
          first_day: v.first_day,
          last_day: several ? v.last_day : v.first_day,
          weekdays: several && v.weekdays.length > 0 ? v.weekdays.map(Number) : null,
          from_minute: hours === "all" ? 0 : toMinutes(from),
          until_minute: hours === "all" ? 1440 : toMinutes(until),
        };
        const { data } = await call(
          api.POST("/units/{unitId}/visitor-passes", {
            params: { path: { unitId: unit_id } },
            body,
          }),
        );
        await onDone({
          id: data.id,
          name: v.visitor_name,
          when: whenOf({ ...body, weekdays: body.weekdays ?? null }),
          code: { token: data.token, digits: data.digits, daily: data.daily },
        });
      }}
    >
      {(form) => {
        const several = form.watch("often") === "several";
        const some = form.watch("hours") === "some";
        return (
          <>
            {units.length !== 1 && (
              <Select
                form={form}
                name="unit_id"
                label={t("To which unit")}
                empty={t("Choose a unit")}
                options={units}
              />
            )}
            <Input form={form} name="visitor_name" label={t("Name of the visitor")} />
            <Select form={form} name="purpose" label={t("Comes for")} options={choices(purposes)} />
            {!form.watch("people").trim() && (
              <Input
                form={form}
                name="party_size"
                type="number"
                min={1}
                max={50}
                label={t("How many people")}
              />
            )}
            <TextArea
              form={form}
              name="people"
              rows={3}
              label={t("Names of a group (optional)")}
              hint={t(
                "One name on each line. The guard then ticks who comes and who leaves, and nobody else of them gets in.",
              )}
            />
            <Select
              form={form}
              name="often"
              label={t("How often")}
              options={[
                ["once", t("One visit")],
                ["several", t("Several visits")],
              ]}
            />
            <div className="grid gap-4 sm:grid-cols-2">
              <Input
                form={form}
                name="first_day"
                type="date"
                min={today()}
                label={several ? t("From") : t("Day")}
              />
              {several && (
                <Input
                  form={form}
                  name="last_day"
                  type="date"
                  min={form.watch("first_day")}
                  label={t("Until")}
                />
              )}
            </div>
            {several && (
              <fieldset>
                <legend className="font-medium">{t("Only on these days (optional)")}</legend>
                <div className="mt-1 flex flex-wrap gap-x-5 gap-y-1">
                  {weekdays.map(({ number, name }) => (
                    <label key={number} className="flex min-h-8 items-center gap-2">
                      <input
                        type="checkbox"
                        value={String(number)}
                        className="size-5 accent-primary"
                        {...form.register("weekdays")}
                      />
                      {name}
                    </label>
                  ))}
                </div>
              </fieldset>
            )}
            {several && (
              <Tick
                form={form}
                name="daily_code"
                label={t("New code each day")}
                hint={t(
                  "The visitor opens a link to see the code of the day. They need a phone with internet.",
                )}
              />
            )}
            <Select
              form={form}
              name="hours"
              label={t("Time of day")}
              options={[
                ["all", t("All day")],
                ["some", t("Between two times")],
              ]}
            />
            {some && (
              <div className="grid gap-4 sm:grid-cols-2">
                <Input form={form} name="from" type="time" label={t("From this time")} />
                <Input form={form} name="until" type="time" label={t("Until this time")} />
              </div>
            )}
            <Tick form={form} name="overnight" label={t("Stays the night")} />
            <Input
              form={form}
              name="registration"
              autoCapitalize="characters"
              label={t("Their vehicle (optional)")}
            />
            <Input
              form={form}
              name="phone"
              type="tel"
              label={t("Their phone number (optional)")}
              hint={t("The guard does not see it. Supervisors and the office do.")}
            />
          </>
        );
      }}
    </FormDialog>
  );
}
