"use client";

import { Plus } from "lucide-react";
import Link from "next/link";
import { useDeferredValue, useState } from "react";
import { z } from "zod";

import { FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call, type Asset } from "@/lib/api/client";
import { chosen, optionalDay, optionalText, text } from "@/lib/forms";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";

import { categoryChoices, useCategories } from "./settings-data";
import { MaintenanceTabs } from "./tabs";

export function Equipment() {
  const { can, may, societyId } = useCurrent();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  const openNew = useOpenNew();
  const [typed, setTyped] = useState("");
  const search = useDeferredValue(typed.trim());
  const assets = usePages(["assets", societyId, search], (cursor) =>
    call(
      api.GET("/societies/{societyId}/assets", {
        params: { path: { societyId }, query: { cursor, search } },
      }),
    ),
  );
  return (
    <>
      <MaintenanceTabs />
      <PageHeader
        title={t("Equipment")}
        intro={
          can("maintenance.ticket.assign") || !can("maintenance.ticket.work")
            ? t("Pumps, lifts, generators and whatever else needs regular care.")
            : t("What you have work on at the moment.")
        }
        action={
          may("maintenance.asset.manage") && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              {t("Add equipment")}
            </Button>
          )
        }
      />
      <input
        type="search"
        aria-label={t("Search equipment")}
        placeholder={t("Number, name or place")}
        className="control mb-4 max-w-sm"
        value={typed}
        onChange={(event) => setTyped(event.target.value)}
      />
      <Loaded query={assets}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {search ? t("No equipment matches.") : t("There is no equipment here.")}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Name")}</th>
                    <th scope="col">{t("Number")}</th>
                    <th scope="col">{t("Place")}</th>
                    <th scope="col">{t("Kind")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((asset) => (
                    <tr key={asset.id}>
                      <td>
                        <Link href={`/equipment/${asset.id}`} className="link">
                          {asset.name}
                        </Link>{" "}
                        {asset.status === "retired" && <Badge>{t("Out of use")}</Badge>}
                      </td>
                      <td data-label={t("Number")}>{asset.code}</td>
                      <td data-label={t("Place")}>{asset.place ?? t("Not recorded")}</td>
                      <td data-label={t("Kind")}>{asset.category_name}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={assets} words={t("Show more")} />
          </Panel>
        )}
      </Loaded>
      {open && <AssetForm onClose={close} onDone={(id) => openNew(`/equipment/${id}`)} />}
    </>
  );
}

const assetForm = z.object({
  name: text(120),
  code: text(40),
  category_id: chosen(say("Choose a kind.")),
  place: optionalText(120),
  manufacturer: optionalText(120),
  model: optionalText(120),
  serial_number: optionalText(120),
  installed_on: optionalDay,
});

/** Adds equipment, or edits what is known about it. */
export function AssetForm({
  asset,
  onClose,
  onDone,
}: {
  asset?: Asset;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const { societyId } = useCurrent();
  const categories = useCategories();
  if (!categories.data) return null;
  return (
    <FormDialog
      title={asset ? t("Edit {name}", { name: asset.name }) : t("Add equipment")}
      schema={assetForm}
      defaults={{
        name: asset?.name ?? "",
        code: asset?.code ?? "",
        category_id: asset?.category_id ?? "",
        place: asset?.place ?? "",
        manufacturer: asset?.manufacturer ?? "",
        model: asset?.model ?? "",
        serial_number: asset?.serial_number ?? "",
        installed_on: asset?.installed_on ?? "",
      }}
      save={asset ? t("Save changes") : t("Add equipment")}
      onClose={onClose}
      onSave={async (values) => {
        if (asset) {
          await call(
            api.PATCH("/assets/{assetId}", {
              params: { path: { assetId: asset.id } },
              body: { ...values, version: asset.version },
            }),
          );
          return onDone(asset.id);
        }
        const { data } = await call(
          api.POST("/societies/{societyId}/assets", {
            params: { path: { societyId } },
            body: values,
          }),
        );
        return onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="name" label={t("Name")} hint={t("Such as Lift in Aster.")} />
          <Input
            form={form}
            name="code"
            label={t("Number")}
            hint={t("As on its label, such as LFT-A.")}
          />
          <Select
            form={form}
            name="category_id"
            label={t("Kind of request")}
            hint={t("It decides which team looks after it.")}
            empty={t("Choose one")}
            options={categoryChoices(categories.data, asset?.category_id)}
          />
          <Input form={form} name="place" label={t("Place (optional)")} />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input form={form} name="manufacturer" label={t("Maker (optional)")} />
            <Input form={form} name="model" label={t("Model (optional)")} />
            <Input form={form} name="serial_number" label={t("Serial number (optional)")} />
            <Input
              form={form}
              name="installed_on"
              type="date"
              label={t("In use since (optional)")}
            />
          </div>
        </>
      )}
    </FormDialog>
  );
}
