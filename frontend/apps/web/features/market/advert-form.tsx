"use client";

import { z } from "zod";

import { FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Prose } from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { unitChoices, useMyRecord } from "@/features/residents/use-my-record";
import { api, call, type Advert } from "@/lib/api/client";
import { optionalMoney, optionalText, text } from "@/lib/forms";
import { typedMoney } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

import { useMarketRules } from "./data";
import { advertKinds, per, type Kind } from "./words";

const isHome = (kind: string) => kind === "rent_out" || kind === "sell_home";

/** Writes an advert, or edits one. */
export function AdvertForm({
  advert,
  kinds = codesOf(advertKinds),
  byOffice = false,
  onClose,
  onDone,
}: {
  advert?: Advert;
  /** What can be chosen in a new one. */
  kinds?: Kind[];
  byOffice?: boolean;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const { societyId } = useCurrent();
  const rules = useMarketRules();
  const mine = useMyRecord();
  const owned = unitChoices((mine.data?.units ?? []).filter((unit) => unit.relation === "owner"));
  const offered = byOffice ? (["service"] as Kind[]) : kinds;
  const currency = rules.data?.currency ?? "INR";
  const schema = z
    .object({
      kind: z.enum(codesOf(advertKinds)),
      unit_id: z.string(),
      title: text(120),
      body: text(3000),
      price_minor: optionalMoney(currency),
      price_per: z.enum(codesOf(per)),
      phone: optionalText(30),
    })
    .refine((value) => !!advert || !isHome(value.kind) || value.unit_id, {
      path: ["unit_id"],
      ...say("Choose the home that it is about."),
    })
    .refine((value) => !byOffice || value.phone, {
      path: ["phone"],
      ...say("Enter the number under which people reach this service."),
    });
  if (!rules.data || (mine.isLoading && !byOffice)) return null;
  return (
    <FormDialog
      title={
        advert ? t("Edit the advert") : byOffice ? t("Recommend a service") : t("Write an advert")
      }
      schema={schema}
      defaults={{
        kind: advert?.kind ?? offered[0]!,
        unit_id: owned.length === 1 ? owned[0]![0] : "",
        title: advert?.title ?? "",
        body: advert?.body ?? "",
        price_minor: advert?.price_minor != null ? typedMoney(advert.price_minor, currency) : "",
        price_per: advert?.price_per ?? "once",
        phone: advert?.phone ?? "",
      }}
      save={advert ? t("Save changes") : t("Publish")}
      onClose={onClose}
      onSave={async ({ kind, unit_id, ...words }, key) => {
        if (advert) {
          await call(
            api.PATCH("/adverts/{advertId}", {
              params: { path: { advertId: advert.id } },
              body: { ...words, version: advert.version },
            }),
          );
          return onDone(advert.id);
        }
        const { data } = await call(
          api.POST("/societies/{societyId}/adverts", {
            params: { path: { societyId }, header: { "Idempotency-Key": key } },
            body: {
              ...words,
              kind,
              unit_id: isHome(kind) ? unit_id : null,
              by_office: byOffice,
            },
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => {
        const kind = form.watch("kind");
        return (
          <>
            {rules.data?.rules && (
              <div className="rounded-md bg-muted p-3 text-sm">
                <p className="font-medium">{t("Rules of this society")}</p>
                <Prose>{rules.data.rules}</Prose>
              </div>
            )}
            {!advert && offered.length > 1 && (
              <Select
                form={form}
                name="kind"
                label={t("What it is")}
                options={choices(advertKinds).filter(([one]) => offered.includes(one as Kind))}
              />
            )}
            {!advert && isHome(kind) && (
              <Select
                form={form}
                name="unit_id"
                label={t("Which home")}
                hint={t("You can offer a home that you own.")}
                empty={t("Choose a unit")}
                options={owned}
              />
            )}
            <Input form={form} name="title" label={t("Title")} />
            <TextArea form={form} name="body" label={t("Description")} rows={4} />
            {kind !== "give" && (
              <div className="grid gap-4 sm:grid-cols-2">
                <Input
                  form={form}
                  name="price_minor"
                  inputMode="decimal"
                  label={t("Price in {currency} (optional)", { currency })}
                />
                <Select
                  form={form}
                  name="price_per"
                  label={t("The price is")}
                  options={choices(per)}
                />
              </div>
            )}
            <Input
              form={form}
              name="phone"
              type="tel"
              label={byOffice ? t("Phone") : t("Phone (optional)")}
              hint={
                byOffice
                  ? undefined
                  : t("All neighbours see it. Without it they write to you here.")
              }
            />
          </>
        );
      }}
    </FormDialog>
  );
}
