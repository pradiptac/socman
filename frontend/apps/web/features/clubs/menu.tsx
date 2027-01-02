"use client";

import { Plus } from "lucide-react";
import { z } from "zod";

import { Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Loaded, Panel, Section } from "@/components/ui";
import { api, call, type ClubDish } from "@/lib/api/client";
import { optionalMoney, optionalText, text } from "@/lib/forms";
import { formatMoney, typedMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";

import { useMenu } from "./data";

/** Dishes by the part of the menu they stand in, in the order of the menu. */
export function sections(menu: ClubDish[]): [string, ClubDish[]][] {
  const out = new Map<string, ClubDish[]>();
  for (const dish of menu) out.set(dish.section, [...(out.get(dish.section) ?? []), dish]);
  return [...out];
}

const dishForm = (currency: string) =>
  z.object({
    section: text(60),
    name: text(80),
    description: optionalText(300),
    price_minor: optionalMoney(currency),
    status: z.enum(["active", "sold_out", "removed"]),
  });

export function Menu({
  facilityId,
  currency,
  manages,
}: {
  facilityId: string;
  currency: string;
  manages: boolean;
}) {
  const menu = useMenu(facilityId);
  const { open, done, show, close, finish } = useDialogs<{ name: "dish"; dish?: ClubDish }>();
  const dish = open?.dish;
  return (
    <Section
      title={t("Menu")}
      action={
        manages && (
          <Button onClick={() => show({ name: "dish" })}>
            <Plus aria-hidden />
            {t("Add a dish")}
          </Button>
        )
      }
    >
      <Done message={done} />
      <Loaded query={menu}>
        {(rows) =>
          rows.length === 0 ? (
            <Panel>
              <Empty>{t("There is nothing on the menu yet.")}</Empty>
            </Panel>
          ) : (
            <Panel className="grid gap-x-12 gap-y-6 p-6 sm:grid-cols-2">
              {sections(rows).map(([name, dishes]) => (
                <div key={name}>
                  <h3 className="mb-1 text-lg font-semibold">{name}</h3>
                  <ul>
                    {dishes.map((d) => (
                      <li key={d.id} className="flex items-baseline justify-between gap-4 py-1.5">
                        <span className="min-w-0">
                          {manages ? (
                            <button
                              type="button"
                              className="link text-left"
                              onClick={() => show({ name: "dish", dish: d })}
                            >
                              {d.name}
                            </button>
                          ) : (
                            d.name
                          )}{" "}
                          {d.status === "sold_out" && <Badge>{t("Sold out")}</Badge>}
                          {d.description && (
                            <span className="block text-sm text-muted-foreground">
                              {d.description}
                            </span>
                          )}
                        </span>
                        <span className="tabular-nums">{formatMoney(d.price_minor, currency)}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              ))}
            </Panel>
          )
        }
      </Loaded>
      {open && (
        <FormDialog
          title={dish ? t("Edit {name}", { name: dish.name }) : t("Add a dish")}
          schema={dishForm(currency)}
          defaults={{
            section: dish?.section ?? menu.data?.at(-1)?.section ?? "",
            name: dish?.name ?? "",
            description: dish?.description ?? "",
            price_minor: dish ? typedMoney(dish.price_minor, currency) : "",
            status: dish?.status ?? "active",
          }}
          save={dish ? t("Save changes") : t("Add dish")}
          onClose={close}
          onSave={async ({ status, ...values }) => {
            const body = { ...values, price_minor: values.price_minor ?? 0 };
            await call(
              dish
                ? api.PATCH("/menu-items/{menuItemId}", {
                    params: { path: { menuItemId: dish.id } },
                    body: { ...body, status, version: dish.version },
                  })
                : api.POST("/facilities/{facilityId}/menu", {
                    params: { path: { facilityId } },
                    body,
                  }),
            );
            await finish(
              dish
                ? t("The menu was changed.")
                : t("{name} is on the menu now.", { name: body.name }),
            );
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="name" label={t("Name")} />
              <Input form={form} name="description" label={t("What it is (optional)")} />
              <div className="grid items-end gap-4 sm:grid-cols-2">
                <Input
                  form={form}
                  name="section"
                  label={t("Part of the menu")}
                  hint={t("Such as Snacks or Drinks.")}
                />
                <Input
                  form={form}
                  name="price_minor"
                  inputMode="decimal"
                  label={t("Price in {currency}", { currency })}
                />
              </div>
              {dish && (
                <Select
                  form={form}
                  name="status"
                  label={t("Can it be ordered?")}
                  options={[
                    ["active", t("Yes")],
                    ["sold_out", t("Sold out for now")],
                    ["removed", t("No, take it off the menu")],
                  ]}
                />
              )}
            </>
          )}
        </FormDialog>
      )}
    </Section>
  );
}
