"use client";

import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, FormDialog, Input, Select, TextArea } from "@/components/forms";
import {
  Badge,
  Button,
  Dialog,
  Empty,
  FormError,
  Loaded,
  Notice,
  Panel,
  Section,
} from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { materialStatus } from "@/features/safety/words";
import {
  api,
  call,
  errorMessage,
  type DeskVisit,
  type GateUnit,
  type MaterialPass,
  type VehicleFound,
} from "@/lib/api/client";
import { headcount, optionalText, text } from "@/lib/forms";
import { formatDay } from "@/lib/format";

import { UnitField } from "./unit-field";
import { atTime, societyPurposes } from "./words";

export type MoreOpen =
  | { name: "for-society" | "ask-things" | "child" | "vehicle" }
  | { name: "park"; visit: DeskVisit }
  | { name: "things-leave" | "things-back"; pass: MaterialPass };

const forSociety = z.object({
  visitor_name: text(120),
  purpose: z.enum(codesOf(societyPurposes)),
  party_size: headcount,
  registration: optionalText(20),
});
const things = z
  .object({
    whose: z.enum(["unit", "society"]),
    unit_id: z.string(),
    items: text(1000),
    carrier_name: text(120),
    registration: optionalText(20),
  })
  .refine((v) => v.whose === "society" || v.unit_id, {
    path: ["unit_id"],
    message: "Choose a unit.",
  });

/** The rarer things that happen at a gate. */
export function MoreDialogs({
  gateId,
  open,
  onClose,
  onDone,
}: {
  gateId: string;
  open: MoreOpen;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const path = { gateId };
  const once = (key: string) => ({ path, header: { "Idempotency-Key": key } });
  const [unit, setUnit] = useState<GateUnit | null>(null);

  switch (open.name) {
    case "for-society":
      return (
        <FormDialog
          title="Someone for the society"
          schema={forSociety}
          defaults={{ visitor_name: "", purpose: "water", party_size: "1", registration: "" }}
          save="Let in"
          onClose={onClose}
          onSave={async (body, key) => {
            await call(api.POST("/gates/{gateId}/society-visits", { params: once(key), body }));
            await onDone(`${body.visitor_name} came in.`);
          }}
        >
          {(form) => (
            <>
              <p>For those who visit nobody’s home. No household is asked.</p>
              <Select
                form={form}
                name="purpose"
                label="Comes for"
                options={choices(societyPurposes)}
              />
              <Input form={form} name="visitor_name" label="Name or company" />
              <Input
                form={form}
                name="registration"
                autoCapitalize="characters"
                label="Vehicle (optional)"
              />
              <Input
                form={form}
                name="party_size"
                type="number"
                min={1}
                max={50}
                label="How many people"
              />
            </>
          )}
        </FormDialog>
      );
    case "ask-things":
      return (
        <FormDialog
          title="Things leave without a pass"
          schema={things}
          defaults={{
            whose: "unit",
            unit_id: "",
            items: "",
            carrier_name: "",
            registration: "",
          }}
          save="Ask whether they may leave"
          onClose={onClose}
          onSave={async ({ whose, unit_id, ...body }, key) => {
            await call(
              api.POST("/gates/{gateId}/material-passes", {
                params: once(key),
                body: { ...body, unit_id: whose === "unit" ? unit_id : null },
              }),
            );
            await onDone(
              whose === "unit"
                ? `The household of ${unit!.code} was asked. The answer appears under “Things that leave”.`
                : "The office was asked. The answer appears under “Things that leave”.",
            );
          }}
        >
          {(form) => (
            <>
              <Select
                form={form}
                name="whose"
                label="Whose things"
                options={[
                  ["unit", "Of a unit"],
                  ["society", "Of the society"],
                ]}
              />
              {form.watch("whose") === "unit" && (
                <UnitField
                  label="From which unit"
                  gateId={gateId}
                  error={form.formState.errors.unit_id?.message}
                  value={unit}
                  onChange={(next) => {
                    setUnit(next);
                    form.setValue("unit_id", next?.id ?? "", {
                      shouldValidate: form.formState.isSubmitted,
                    });
                  }}
                />
              )}
              <TextArea form={form} name="items" label="What leaves" rows={2} />
              <Input form={form} name="carrier_name" label="Who takes them" />
              <Input
                form={form}
                name="registration"
                autoCapitalize="characters"
                label="Vehicle (optional)"
              />
            </>
          )}
        </FormDialog>
      );
    case "child":
      return <ChildLeaves gateId={gateId} onClose={onClose} onDone={onDone} />;
    case "vehicle":
      return <VehicleCheck gateId={gateId} onClose={onClose} />;
    case "park":
      return <Park gateId={gateId} visit={open.visit} onClose={onClose} onDone={onDone} />;
    case "things-leave":
    case "things-back": {
      const leaves = open.name === "things-leave";
      const body = { material_pass_id: open.pass.id };
      return (
        <ActionDialog
          title={leaves ? "Do these things leave now?" : "Are these things back?"}
          confirm={leaves ? "They leave" : "They are back"}
          tone="primary"
          onClose={onClose}
          onSave={async () => {
            await call(
              leaves
                ? api.POST("/gates/{gateId}/material-exits", { params: { path }, body })
                : api.POST("/gates/{gateId}/material-returns", { params: { path }, body }),
            );
            await onDone(leaves ? "The things have left." : "The things are back.");
          }}
        >
          <p className="text-lg whitespace-pre-line">{open.pass.items}</p>
          <p>Compare them with what you see.</p>
        </ActionDialog>
      );
    }
  }
}

function ChildLeaves({
  gateId,
  onClose,
  onDone,
}: {
  gateId: string;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const [unit, setUnit] = useState<GateUnit | null>(null);
  const children = useQuery({
    queryKey: ["gate-children", gateId, unit?.id],
    queryFn: async () =>
      (
        await call(
          api.GET("/gates/{gateId}/children", {
            params: { path: { gateId }, query: { unit_id: unit!.id } },
          }),
        )
      ).data,
    enabled: unit !== null,
    staleTime: 0,
  });
  const record = useMutation({
    mutationFn: (child: { id: string; name: string }) =>
      call(
        api.POST("/gates/{gateId}/child-exits", {
          params: { path: { gateId } },
          body: { child_alert_id: child.id },
        }),
      ),
    onSuccess: (_, child) => onDone(`The household was told that ${child.name} left.`),
  });
  return (
    <Dialog title="A child leaves alone" onClose={onClose}>
      <div className="space-y-4">
        <p>Ask the child for the name and the unit. Do not hold the child back.</p>
        <UnitField label="Unit of the child" gateId={gateId} value={unit} onChange={setUnit} />
        <FormError message={record.error ? errorMessage(record.error) : undefined} />
        {unit && (
          <Loaded query={children}>
            {(rows) =>
              rows.length === 0 ? (
                <Notice>
                  No parent in {unit.code} asked to be told. There is nothing to record.
                </Notice>
              ) : (
                <ul className="space-y-3">
                  {rows.map((child) => (
                    <li key={child.id}>
                      <Button
                        variant="primary"
                        className="min-h-14 w-full text-lg"
                        busy={record.isPending}
                        onClick={() => record.mutate(child)}
                      >
                        {child.name} leaves
                      </Button>
                    </li>
                  ))}
                </ul>
              )
            }
          </Loaded>
        )}
      </div>
      <div className="mt-6 flex justify-end">
        <Button onClick={onClose}>Close</Button>
      </div>
    </Dialog>
  );
}

const plateForm = z.object({ registration: text(20) });

export function VehicleCheck({ gateId, onClose }: { gateId: string; onClose: () => void }) {
  const [found, setFound] = useState<VehicleFound>();
  if (!found) {
    return (
      <FormDialog
        title="Whose vehicle is this?"
        schema={plateForm}
        defaults={{ registration: "" }}
        save="Look up"
        onClose={onClose}
        onSave={async (body) => {
          const path = { params: { path: { gateId } } };
          setFound(
            (await call(api.POST("/gates/{gateId}/vehicle-checks", { ...path, body }))).data,
          );
        }}
      >
        {(form) => (
          <Input
            form={form}
            name="registration"
            autoCapitalize="characters"
            label="Number of the vehicle"
            hint="The whole number. That you looked is recorded."
          />
        )}
      </FormDialog>
    );
  }
  const { unit, visitor } = found;
  return (
    <Dialog title={found.registration} onClose={onClose}>
      <div className="space-y-4 text-lg">
        {found.blocked && <Notice tone="error">The society does not let this vehicle in.</Notice>}
        {unit && (
          <div>
            <p>
              <span className="text-xl font-semibold">{unit.unit_code}</span>, {unit.building_name}
            </p>
            <p>{unit.host_names || "Nobody is recorded there."}</p>
            {unit.description && <p>{unit.description}</p>}
            <p>
              {unit.parking
                ? `Their parking place: ${unit.parking}`
                : "They have no parking place on record."}
            </p>
          </div>
        )}
        {visitor && (
          <div>
            <p>
              <span className="text-xl font-semibold">{visitor.name}</span> is visiting
              {visitor.unit_code && ` ${visitor.unit_code}`} since {atTime(visitor.entered_at)}.
            </p>
            {visitor.parking && <p>Parks at {visitor.parking}.</p>}
          </div>
        )}
        {!unit && !visitor && <p>Nobody here has registered this vehicle.</p>}
      </div>
      <div className="mt-6 flex flex-wrap justify-end gap-3">
        <Button onClick={() => setFound(undefined)}>Look up another</Button>
        <Button variant="primary" onClick={onClose}>
          Done
        </Button>
      </div>
    </Dialog>
  );
}

const parkForm = z.object({ parking_place_id: z.string().transform((id) => id || null) });

function Park({
  gateId,
  visit,
  onClose,
  onDone,
}: {
  gateId: string;
  visit: DeskVisit;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const path = { params: { path: { gateId } } };
  const places = useQuery({
    queryKey: ["visitor-parking", gateId],
    queryFn: async () => (await call(api.GET("/gates/{gateId}/visitor-parking", path))).data,
    staleTime: 0,
    gcTime: 0,
  });
  if (!places.data) {
    return (
      <Dialog title={`Parking for ${visit.visitor_name}`} onClose={onClose}>
        <Loaded query={places}>{() => null}</Loaded>
      </Dialog>
    );
  }
  const now = places.data.find((place) => place.visitor?.visit_id === visit.id);
  const free = places.data.filter((place) => !place.visitor || place === now);
  return (
    <FormDialog
      title={`Parking for ${visit.visitor_name}`}
      schema={parkForm}
      defaults={{ parking_place_id: now?.id ?? "" }}
      save="Save"
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/gates/{gateId}/visitor-parking", {
            ...path,
            body: { ...body, visit_id: visit.id },
          }),
        );
        const place = free.find((one) => one.id === body.parking_place_id);
        await onDone(
          place
            ? `${visit.visitor_name} parks at ${place.label}.`
            : `${visit.visitor_name} has no parking place.`,
        );
      }}
    >
      {(form) => (
        <>
          <p>
            {free.length} of {places.data.length} places for visitors are free. A place is free
            again when its visitor leaves.
          </p>
          <Select
            form={form}
            name="parking_place_id"
            label="Place"
            empty="None"
            options={free.map((place) => [place.id, place.label])}
          />
        </>
      )}
    </FormDialog>
  );
}

/** What may leave today, what waits for an answer and what has to come back. */
export function ThingsHere({
  gateId,
  onShow,
}: {
  gateId: string;
  onShow: (name: "things-leave" | "things-back", pass: MaterialPass) => void;
}) {
  const passes = useQuery({
    queryKey: ["gate-material", gateId],
    queryFn: async () =>
      (await call(api.GET("/gates/{gateId}/material-passes", { params: { path: { gateId } } })))
        .data,
    staleTime: 0,
    refetchInterval: (query) =>
      query.state.data?.some((pass) => pass.status === "waiting") ? 5_000 : 60_000,
  });
  return (
    <Section title="Things that leave">
      <Loaded query={passes}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>Nothing has a pass for today.</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((pass) => (
                  <li
                    key={pass.id}
                    className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3"
                  >
                    <div className="min-w-0">
                      <p className="text-lg font-semibold break-words">{pass.items}</p>
                      <p>
                        {pass.unit_code ?? "The society"}, taken by {pass.carrier_name}
                        {pass.registration && `, ${pass.registration}`}
                      </p>
                      <p>
                        <Badge attention={pass.status === "waiting" || pass.late}>
                          {materialStatus[pass.status]}
                        </Badge>
                        {pass.back_by && (
                          <span className="text-sm text-muted-foreground">
                            {" "}
                            Back by {formatDay(pass.back_by)}
                          </span>
                        )}
                      </p>
                    </div>
                    {pass.status === "approved" && (
                      <Button onClick={() => onShow("things-leave", pass)}>
                        They leave<span className="sr-only">: {pass.items}</span>
                      </Button>
                    )}
                    {pass.status === "left" && (
                      <Button onClick={() => onShow("things-back", pass)}>
                        They are back<span className="sr-only">: {pass.items}</span>
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}
