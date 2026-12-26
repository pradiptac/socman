"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useDeferredValue, useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Select } from "@/components/forms";
import {
  Button,
  Empty,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { MyParking } from "@/features/property/parking";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type Vehicle } from "@/lib/api/client";
import { chosen, optionalText } from "@/lib/forms";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { PersonField, type Person } from "./person-search";
import { unitChoices, useMyRecord } from "./use-my-record";
import { vehicleKinds } from "./words";

const newVehicle = z
  .object({
    resident_id: chosen(say("Choose a person.")),
    unit_id: chosen(say("Choose a unit.")),
    kind: z.enum(codesOf(vehicleKinds)),
    registration: optionalText(20),
    description: optionalText(100),
  })
  .refine((v) => v.registration || (v.kind !== "car" && v.kind !== "motorcycle"), {
    path: ["registration"],
    error: () => t("Enter the registration number."),
  });

function useVehicles(filter: { search?: string; unit_id?: string }) {
  const { societyId } = useCurrent();
  return usePages(["vehicles", societyId, filter], (cursor) =>
    call(
      api.GET("/societies/{societyId}/vehicles", {
        params: { path: { societyId }, query: { ...filter, cursor } },
      }),
    ),
  );
}

export function Vehicles() {
  const { can, may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<
    { name: "add" } | { name: "remove"; vehicle: Vehicle }
  >();
  const [typed, setTyped] = useState("");
  const search = useDeferredValue(typed.trim());
  const vehicles = useVehicles({ search });
  const office = can("resident.profile.view");
  return (
    <>
      <PageHeader
        title={t("Vehicles")}
        intro={
          office
            ? t("Vehicles of everyone who owns or lives in a unit today.")
            : t("Your vehicles and those of your household.")
        }
        action={
          may("resident.vehicle.manage") && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              {t("Add vehicle")}
            </Button>
          )
        }
      />
      <Done message={done} />
      {office && (
        <input
          type="search"
          aria-label={t("Search vehicles by registration or unit number")}
          placeholder={t("Registration or unit number")}
          className="control mb-4 max-w-sm"
          value={typed}
          onChange={(event) => setTyped(event.target.value)}
        />
      )}
      <Loaded query={vehicles}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {search
                  ? t("No vehicle matches this search.")
                  : t("No vehicles are registered yet.")}
              </Empty>
            ) : (
              <VehicleTable
                rows={rows}
                onRemove={
                  may("resident.vehicle.manage") && ((vehicle) => show({ name: "remove", vehicle }))
                }
              />
            )}
            <LoadMore query={vehicles} words={t("Show more vehicles")} />
          </Panel>
        )}
      </Loaded>
      {!office && (
        <div className="mt-10">
          <MyParking />
        </div>
      )}
      {open?.name === "add" && <AddVehicle onClose={close} onDone={finish} />}
      {open?.name === "remove" && (
        <ActionDialog
          title={t("Remove {value}?", { value: nameOf(open.vehicle) })}
          confirm={t("Remove vehicle")}
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/vehicles/{vehicleId}", {
                params: { path: { vehicleId: open.vehicle.id } },
              }),
            );
            await finish(t("{value} was removed.", { value: nameOf(open.vehicle) }));
          }}
        >
          <p>
            {t("It no longer counts as a vehicle of {unit_code}.", {
              unit_code: open.vehicle.unit_code,
            })}
          </p>
        </ActionDialog>
      )}
    </>
  );
}

const nameOf = (vehicle: Vehicle) =>
  vehicle.registration ?? vehicle.description ?? vehicleKinds[vehicle.kind];

function VehicleTable({
  rows,
  onRemove,
}: {
  rows: Vehicle[];
  onRemove?: false | ((vehicle: Vehicle) => void);
}) {
  const { can } = useCurrent();
  return (
    <table className="table">
      <thead>
        <tr>
          <th scope="col">{t("Vehicle")}</th>
          <th scope="col">{t("Unit")}</th>
          <th scope="col">{t("Belongs to")}</th>
          {onRemove && (
            <th scope="col">
              <span className="sr-only">{t("Actions")}</span>
            </th>
          )}
        </tr>
      </thead>
      <tbody>
        {rows.map((vehicle) => (
          <tr key={vehicle.id}>
            <td>
              <span className="font-semibold">{nameOf(vehicle)}</span>
              <p className="text-sm text-muted-foreground">
                {vehicleKinds[vehicle.kind]}
                {vehicle.registration && vehicle.description && `, ${vehicle.description}`}
              </p>
            </td>
            <td data-label={t("Unit")}>{vehicle.unit_code}</td>
            <td data-label={t("Belongs to")}>
              {can("resident.profile.view") ? (
                <Link href={`/residents/${vehicle.resident_id}`} className="link">
                  {vehicle.resident_name}
                </Link>
              ) : (
                vehicle.resident_name
              )}
            </td>
            {onRemove && (
              <td className="sm:text-right">
                {vehicle.can_remove && (
                  <Button variant="quiet" onClick={() => onRemove(vehicle)}>
                    {t("Remove")}
                    <span className="sr-only"> {nameOf(vehicle)}</span>
                  </Button>
                )}
              </td>
            )}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** The vehicles of one unit, for its page. */
export function UnitVehicles({ unitId }: { unitId: string }) {
  const vehicles = useVehicles({ unit_id: unitId });
  return (
    <Section title={t("Vehicles")}>
      <Loaded query={vehicles}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("No vehicles are registered.")}</Empty>
            ) : (
              <VehicleTable rows={rows} />
            )}
            <LoadMore query={vehicles} words={t("Show more vehicles")} />
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

function AddVehicle({
  onClose,
  onDone,
}: {
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const { can, societyId } = useCurrent();
  // The office registers for anyone. A resident does it for themselves.
  const office = can("resident.profile.view");
  const mine = useMyRecord();
  const [person, setPerson] = useState<Person | null>(null);
  const theirs = useQuery({
    queryKey: ["resident", person?.id],
    queryFn: async () =>
      (
        await call(
          api.GET("/residents/{residentId}", { params: { path: { residentId: person!.id } } }),
        )
      ).data,
    enabled: office && person !== null,
  });
  const units = unitChoices((office ? (person ? theirs.data : undefined) : mine.data)?.units ?? []);
  if (!office && !mine.data) return null;
  return (
    <FormDialog
      title={t("Add a vehicle")}
      schema={newVehicle}
      defaults={{
        resident_id: office ? "" : mine.data!.id,
        unit_id: !office && units.length === 1 ? units[0]![0] : "",
        kind: "car",
        registration: "",
        description: "",
      }}
      save={t("Add vehicle")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/societies/{societyId}/vehicles", { params: { path: { societyId } }, body }),
        );
        await onDone(t("The vehicle was added."));
      }}
    >
      {(form) => (
        <>
          {office && (
            <PersonField
              label={t("Whose vehicle")}
              error={form.formState.errors.resident_id?.message}
              value={person}
              onChange={(next) => {
                setPerson(next);
                form.setValue("unit_id", "");
                form.setValue("resident_id", next?.id ?? "", {
                  shouldValidate: form.formState.isSubmitted,
                });
              }}
            />
          )}
          {person && theirs.data && units.length === 0 && (
            <Notice tone="warning">
              {t("{name} neither owns nor lives in a unit today, so no vehicle can be added.", {
                name: person.name,
              })}
            </Notice>
          )}
          {units.length > 0 && (
            <Select
              form={form}
              name="unit_id"
              label={t("Unit")}
              empty={t("Choose a unit")}
              options={units}
            />
          )}
          <Select form={form} name="kind" label={t("Kind")} options={choices(vehicleKinds)} />
          <Input
            form={form}
            name="registration"
            autoCapitalize="characters"
            label={t("Registration number")}
            hint={t("Leave it empty for a bicycle.")}
          />
          <Input
            form={form}
            name="description"
            label={t("Description (optional)")}
            hint={t("Such as the make and colour.")}
          />
        </>
      )}
    </FormDialog>
  );
}
