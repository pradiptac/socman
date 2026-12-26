"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, Input, Select, type Form } from "@/components/forms";
import { Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, type Building } from "@/lib/api/client";
import { chosen, optionalText, text } from "@/lib/forms";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { numberUnits } from "./numbering";
import { useBuildings } from "./use-buildings";
import { area, floor } from "./unit-form";
import { choices, codesOf, floorName, unitTypes } from "./words";

export function Buildings() {
  const { may, societyId } = useCurrent();
  const buildings = useBuildings();
  const { open, done, show, close, finish } = useDialogs<
    { name: "create" } | { name: "edit" | "many" | "one" | "floor"; building: Building }
  >();
  const mayManage = may("property.unit.manage");
  return (
    <>
      <PageHeader
        title="Buildings"
        intro={
          <>
            Towers, wings or rows of houses. Their units are listed under{" "}
            <Link href="/units" className="link">
              Units
            </Link>
            .
          </>
        }
        action={
          mayManage && (
            <Button variant="primary" onClick={() => show({ name: "create" })}>
              <Plus aria-hidden />
              Add building
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={buildings}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                There are no buildings yet.{" "}
                {mayManage && "Add the first one, then number its units in one step."}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Building</th>
                    <th scope="col">Units</th>
                    {mayManage && (
                      <th scope="col">
                        <span className="sr-only">Actions</span>
                      </th>
                    )}
                  </tr>
                </thead>
                <tbody>
                  {rows.map((building) => (
                    <tr key={building.id}>
                      <td>
                        <p className="font-semibold">{building.name}</p>
                        <p className="text-sm text-muted-foreground">Code {building.code}</p>
                      </td>
                      <td data-label="Units">{building.unit_count}</td>
                      {mayManage && (
                        <td>
                          <div className="flex flex-wrap gap-x-4 sm:justify-end">
                            {(
                              [
                                ["many", "Add several units", "to"],
                                ["one", "Add one unit", "to"],
                                ["floor", "Name a floor", "of"],
                                ["edit", "Edit", ""],
                              ] as const
                            ).map(([name, words, link]) => (
                              <Button
                                key={name}
                                variant="quiet"
                                onClick={() => show({ name, building })}
                              >
                                {words}
                                <span className="sr-only">
                                  {" "}
                                  {link} {building.name}
                                </span>
                              </Button>
                            ))}
                          </div>
                        </td>
                      )}
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Panel>
        )}
      </Loaded>

      {open?.name === "create" && (
        <FormDialog
          title="Add building"
          schema={buildingForm}
          defaults={{ code: "", name: "" }}
          save="Add building"
          onClose={close}
          onSave={async (body) => {
            await call(
              api.POST("/societies/{societyId}/buildings", {
                params: { path: { societyId } },
                body,
              }),
            );
            await finish(`${body.name} was added. Next, add its units.`);
          }}
        >
          {(form) => <BuildingFields form={form} />}
        </FormDialog>
      )}
      {open?.name === "edit" && (
        <FormDialog
          title={`Edit ${open.building.name}`}
          schema={buildingForm}
          defaults={{ code: open.building.code, name: open.building.name }}
          save="Save changes"
          onClose={close}
          onSave={async (values) => {
            await call(
              api.PATCH("/buildings/{buildingId}", {
                params: { path: { buildingId: open.building.id } },
                body: { ...values, version: open.building.version },
              }),
            );
            await finish("Changes saved.");
          }}
        >
          {(form) => <BuildingFields form={form} />}
        </FormDialog>
      )}
      {open?.name === "many" && (
        <AddUnits building={open.building} onClose={close} onDone={finish} />
      )}
      {open?.name === "one" && (
        <FormDialog
          title={`Add a unit to ${open.building.name}`}
          schema={oneUnit}
          defaults={{ code: "", unit_type: "apartment", floor_number: "", area_sq_m: "" }}
          save="Add unit"
          onClose={close}
          onSave={async (unit) => {
            await call(
              api.POST("/buildings/{buildingId}/units", {
                params: { path: { buildingId: open.building.id } },
                body: { units: [unit] },
              }),
            );
            await finish(`${unit.code} was added to ${open.building.name}.`);
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="code" label="Number" hint="As on the door, such as A-101." />
              <Select form={form} name="unit_type" label="Type" options={choices(unitTypes)} />
              <div className="grid gap-4 sm:grid-cols-2">
                <Input
                  form={form}
                  name="floor_number"
                  inputMode="numeric"
                  label="Floor (optional)"
                  hint="0 is the ground floor."
                />
                <Input
                  form={form}
                  name="area_sq_m"
                  inputMode="decimal"
                  label="Area (optional)"
                  hint="In square metres."
                />
              </div>
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "floor" && (
        <NameFloor building={open.building} onClose={close} onDone={finish} />
      )}
    </>
  );
}

const buildingForm = z.object({ code: text(20), name: text(120) });

function BuildingFields({ form }: { form: Form<z.input<typeof buildingForm>> }) {
  return (
    <>
      <Input form={form} name="name" label="Name" hint="Such as Tower A or Jasmine Row." />
      <Input form={form} name="code" label="Code" hint="A short form, such as A." />
    </>
  );
}

const oneUnit = z.object({
  code: text(30),
  unit_type: z.enum(codesOf(unitTypes)),
  floor_number: floor,
  area_sq_m: area,
});

const whole = (min: number, max: number) =>
  z
    .string()
    .trim()
    .regex(/^\d+$/, "Enter a whole number.")
    .transform(Number)
    .refine((n) => n >= min && n <= max, `Enter a number from ${min} to ${max}.`);
const most = 500;
const manyUnits = z
  .object({
    prefix: z.string().trim().max(20, "This is too long."),
    first: whole(0, 200),
    last: whole(0, 200),
    perFloor: whole(1, 99),
    unit_type: z.enum(codesOf(unitTypes)),
    area_sq_m: area,
  })
  .refine((v) => v.last >= v.first, {
    path: ["last"],
    message: "Choose the first floor or a higher one.",
  })
  .refine((v) => (v.last - v.first + 1) * v.perFloor <= most, {
    path: ["perFloor"],
    message: `Add at most ${most} units at a time.`,
  });

function AddUnits({
  building,
  onClose,
  onDone,
}: {
  building: Building;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={`Add several units to ${building.name}`}
      schema={manyUnits}
      defaults={{
        prefix: `${building.code}-`,
        first: "1",
        last: "",
        perFloor: "",
        unit_type: "apartment",
        area_sq_m: "",
      }}
      save="Add units"
      onClose={onClose}
      onSave={async ({ unit_type, area_sq_m, ...pattern }) => {
        const units = numberUnits(pattern).map((unit) => ({ ...unit, unit_type, area_sq_m }));
        const { data } = await call(
          api.POST("/buildings/{buildingId}/units", {
            params: { path: { buildingId: building.id } },
            body: { units },
          }),
        );
        await onDone(`${data.count} units were added to ${building.name}.`);
      }}
    >
      {(form) => {
        const pattern = manyUnits.safeParse(form.watch());
        const codes = pattern.success ? numberUnits(pattern.data).map((unit) => unit.code) : [];
        return (
          <>
            <div className="grid gap-4 sm:grid-cols-3">
              <Input form={form} name="first" inputMode="numeric" label="First floor" />
              <Input form={form} name="last" inputMode="numeric" label="Last floor" />
              <Input form={form} name="perFloor" inputMode="numeric" label="Units per floor" />
            </div>
            <Input
              form={form}
              name="prefix"
              label="Start of each number"
              hint="Floor and position follow it: A-101 is the first unit on floor 1."
            />
            <div className="grid gap-4 sm:grid-cols-2">
              <Select form={form} name="unit_type" label="Type" options={choices(unitTypes)} />
              <Input
                form={form}
                name="area_sq_m"
                inputMode="decimal"
                label="Area in square metres (optional)"
              />
            </div>
            <p role="status" className="rounded-md bg-muted px-3 py-2">
              {codes.length === 0
                ? "Fill in the floors to see the numbers before you add them."
                : `This adds ${codes.length} units: ${summary(codes)}.`}
            </p>
          </>
        );
      }}
    </FormDialog>
  );
}

const summary = (codes: string[]) =>
  codes.length <= 6
    ? codes.join(", ")
    : `${codes.slice(0, 4).join(", ")} and so on to ${codes.at(-1)}`;

const floorForm = z.object({ floor: chosen("Choose a floor."), name: optionalText(60) });

function NameFloor({
  building,
  onClose,
  onDone,
}: {
  building: Building;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const floors = useQuery({
    queryKey: ["floors", building.id],
    queryFn: async () =>
      (
        await call(
          api.GET("/buildings/{buildingId}/floors", {
            params: { path: { buildingId: building.id } },
          }),
        )
      ).data,
  });
  return (
    <FormDialog
      title={`Name a floor of ${building.name}`}
      schema={floorForm}
      defaults={{ floor: "", name: "" }}
      save="Save name"
      onClose={onClose}
      onSave={async ({ floor: id, name }) => {
        const version = floors.data!.find((f) => f.id === id)!.version;
        await call(
          api.PATCH("/floors/{floorId}", {
            params: { path: { floorId: id } },
            body: { name, version },
          }),
        );
        await onDone(name ? `The floor is now called ${name}.` : "The floor goes by its number.");
      }}
    >
      {(form) => (
        <Loaded query={floors}>
          {(list) =>
            list.length === 0 ? (
              <p>Floors appear here once the building has units on them.</p>
            ) : (
              <>
                <Select
                  form={form}
                  name="floor"
                  label="Floor"
                  empty="Choose a floor"
                  options={list.map((f) => [
                    f.id,
                    floorName({ floor_number: f.number }) + (f.name ? `, ${f.name}` : ""),
                  ])}
                />
                <Input
                  form={form}
                  name="name"
                  label="Name"
                  hint="Such as Podium. Leave it empty to go back to the number."
                />
              </>
            )
          }
        </Loaded>
      )}
    </FormDialog>
  );
}
