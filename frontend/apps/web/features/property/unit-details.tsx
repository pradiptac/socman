"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Loaded, PageHeader } from "@/components/ui";
import { UnitCards } from "@/features/devices/cards";
import { UnitVehicles } from "@/features/residents/vehicles";
import { api, call, type Unit } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { t } from "@/lib/language";
import { onlyResident } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { Agreements } from "./agreements";
import { Occupants } from "./occupancies";
import { Owners } from "./ownerships";
import { area, floor } from "./unit-form";
import { choices, codesOf, floorName, unitTypes } from "./words";

export function UnitDetails({ id }: { id: string }) {
  const { me, can, may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: "edit"; unit: Unit }>();
  const query = useQuery({
    queryKey: ["unit", id],
    queryFn: async () =>
      (await call(api.GET("/units/{unitId}", { params: { path: { unitId: id } } }))).data,
  });
  return (
    <>
      <p className="mb-4">
        <Link href="/units" className="link">
          {onlyResident(me) ? t("Your units") : t("All units")}
        </Link>
      </p>
      <Loaded query={query}>
        {(unit) => (
          <>
            <PageHeader
              title={unit.code}
              intro={[
                unitTypes[unit.unit_type],
                unit.building_name,
                floorName(unit),
                unit.area_sq_m && `${unit.area_sq_m} m²`,
              ]
                .filter(Boolean)
                .join(", ")}
              action={
                <div className="flex flex-wrap items-center gap-3">
                  {unit.status === "retired" && <Badge>{t("Retired")}</Badge>}
                  {may("property.unit.manage") && (
                    <Button onClick={() => show({ name: "edit", unit })}>{t("Edit unit")}</Button>
                  )}
                </div>
              }
            />
            <Done message={done} />
            <div className="space-y-10">
              <Owners unit={unit} />
              <Occupants unit={unit} />
              {can("property.agreement.view") && <Agreements unit={unit} />}
              {can("resident.vehicle.view") && <UnitVehicles unitId={unit.id} />}
              {can("security.card.view") && <UnitCards unitId={unit.id} />}
            </div>
          </>
        )}
      </Loaded>
      {open && (
        <FormDialog
          title={t("Edit {code}", { code: open.unit.code })}
          schema={unitChange}
          defaults={{
            code: open.unit.code,
            unit_type: open.unit.unit_type,
            floor_number: open.unit.floor_number?.toString() ?? "",
            area_sq_m: open.unit.area_sq_m?.toString() ?? "",
            status: open.unit.status,
          }}
          save={t("Save changes")}
          onClose={close}
          onSave={async (values) => {
            await call(
              api.PATCH("/units/{unitId}", {
                params: { path: { unitId: id } },
                body: { ...values, version: open.unit.version },
              }),
            );
            await finish(t("Changes saved."));
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="code" label={t("Number")} />
              <Select form={form} name="unit_type" label={t("Type")} options={choices(unitTypes)} />
              <div className="grid gap-4 sm:grid-cols-2">
                <Input
                  form={form}
                  name="floor_number"
                  inputMode="numeric"
                  label={t("Floor (optional)")}
                  hint={t("0 is the ground floor.")}
                />
                <Input
                  form={form}
                  name="area_sq_m"
                  inputMode="decimal"
                  label={t("Area (optional)")}
                  hint={t("In square metres.")}
                />
              </div>
              <Select
                form={form}
                name="status"
                label={t("Status")}
                hint={t(
                  "A retired unit no longer exists, for example because it was merged with another. Its history stays.",
                )}
                options={[
                  ["active", t("In use")],
                  ["retired", t("Retired")],
                ]}
              />
            </>
          )}
        </FormDialog>
      )}
    </>
  );
}

const unitChange = z.object({
  code: text(30),
  unit_type: z.enum(codesOf(unitTypes)),
  floor_number: floor,
  area_sq_m: area,
  status: z.enum(["active", "retired"]),
});
