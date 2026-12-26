"use client";

import { Plus } from "lucide-react";
import { useDeferredValue, useState } from "react";
import { z } from "zod";

import { Done, FormDialog, Input, Select, TextArea } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { UnitPicker, type PickedUnit } from "@/features/finance/unit-picker";
import { api, call, type ParkingPlace } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

function useParking(search = "") {
  const { societyId } = useCurrent();
  return usePages(["parking", societyId, search], (cursor) =>
    call(
      api.GET("/societies/{societyId}/parking-places", {
        params: { path: { societyId }, query: { search: search || undefined, cursor } },
      }),
    ),
  );
}

const manyForm = z.object({
  labels: z.string().transform((typed, ctx) => {
    const labels = typed
      .split(/[\n,]/)
      .map((label) => label.trim())
      .filter(Boolean);
    if (labels.length > 0) return labels;
    ctx.addIssue({ code: "custom", message: "Enter at least one place." });
    return z.NEVER;
  }),
  use: z.enum(["units", "visitors"]),
});

export function Parking() {
  const { may, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<
    { name: "add" } | { name: "change"; place: ParkingPlace }
  >();
  const [typed, setTyped] = useState("");
  const search = useDeferredValue(typed.trim());
  const places = useParking(search);
  const manages = may("property.parking.manage");
  return (
    <>
      <PageHeader
        title="Parking"
        intro="Which place belongs to which unit, and where visitors can park. Guards see it when they look up a vehicle."
        action={
          manages && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              Add places
            </Button>
          )
        }
      />
      <Done message={done} />
      <input
        type="search"
        aria-label="Search by place or unit"
        placeholder="Place or unit number"
        className="control mb-4 max-w-sm"
        value={typed}
        onChange={(event) => setTyped(event.target.value)}
      />
      <Loaded query={places}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{search ? "No place matches this search." : "There are no places yet."}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Place</th>
                    <th scope="col">For</th>
                    {manages && (
                      <th scope="col">
                        <span className="sr-only">Actions</span>
                      </th>
                    )}
                  </tr>
                </thead>
                <tbody>
                  {rows.map((place) => (
                    <tr key={place.id}>
                      <td>
                        <span className="font-semibold">{place.label}</span>{" "}
                        {place.status === "closed" && <Badge>Not in use</Badge>}
                      </td>
                      <td data-label="For">
                        {place.for_visitors ? "Visitors" : (place.unit_code ?? "Nobody yet")}
                      </td>
                      {manages && (
                        <td className="sm:text-right">
                          <Button variant="quiet" onClick={() => show({ name: "change", place })}>
                            Change<span className="sr-only"> {place.label}</span>
                          </Button>
                        </td>
                      )}
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={places} words="Show more places" />
          </Panel>
        )}
      </Loaded>
      {open?.name === "add" && (
        <FormDialog
          title="Add parking places"
          schema={manyForm}
          defaults={{ labels: "", use: "units" }}
          save="Add places"
          onClose={close}
          onSave={async ({ labels, use }) => {
            const { data } = await call(
              api.POST("/societies/{societyId}/parking-places", {
                params: { path: { societyId } },
                body: { labels, for_visitors: use === "visitors" },
              }),
            );
            await finish(
              data.added === 1 ? "1 place was added." : `${data.added} places were added.`,
            );
          }}
        >
          {(form) => (
            <>
              <TextArea
                form={form}
                name="labels"
                rows={6}
                label="Names of the places"
                hint="One on each line, as they are painted on the ground, such as B1-12."
              />
              <Select
                form={form}
                name="use"
                label="For whom"
                options={[
                  ["units", "Units"],
                  ["visitors", "Visitors"],
                ]}
              />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "change" && (
        <ChangePlace place={open.place} onClose={close} onDone={finish} />
      )}
    </>
  );
}

const placeForm = z.object({
  label: text(30),
  use: z.enum(["unit", "visitors", "nobody", "closed"]),
  unit_id: z.string(),
});

function ChangePlace({
  place,
  onClose,
  onDone,
}: {
  place: ParkingPlace;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const [unit, setUnit] = useState<PickedUnit | null>(
    place.unit_id && place.unit_code ? { id: place.unit_id, code: place.unit_code } : null,
  );
  return (
    <FormDialog
      title={`Change ${place.label}`}
      schema={placeForm.refine((v) => v.use !== "unit" || v.unit_id, {
        path: ["unit_id"],
        message: "Choose a unit.",
      })}
      defaults={{
        label: place.label,
        use:
          place.status === "closed"
            ? "closed"
            : place.for_visitors
              ? "visitors"
              : place.unit_id
                ? "unit"
                : "nobody",
        unit_id: place.unit_id ?? "",
      }}
      save="Save changes"
      onClose={onClose}
      onSave={async ({ label, use, unit_id }) => {
        await call(
          api.PATCH("/parking-places/{parkingPlaceId}", {
            params: { path: { parkingPlaceId: place.id } },
            body: {
              label,
              for_visitors: use === "visitors",
              unit_id: use === "unit" ? unit_id : null,
              status: use === "closed" ? "closed" : "active",
              version: place.version,
            },
          }),
        );
        await onDone("Changes saved.");
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="label" label="Name of the place" />
          <Select
            form={form}
            name="use"
            label="For whom"
            options={[
              ["unit", "A unit"],
              ["visitors", "Visitors"],
              ["nobody", "Nobody yet"],
              ["closed", "Not in use"],
            ]}
          />
          {form.watch("use") === "unit" && (
            <UnitPicker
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
        </>
      )}
    </FormDialog>
  );
}

/** For residents, beside their vehicles. */
export function MyParking() {
  const places = useParking();
  if (!places.data?.length) return null;
  return (
    <Section title="Your parking places">
      <Panel>
        <ul className="divide-y divide-border">
          {places.data.map((place) => (
            <li key={place.id} className="px-4 py-3">
              <span className="font-semibold">{place.label}</span>
              <span className="text-muted-foreground">, {place.unit_code}</span>
            </li>
          ))}
        </ul>
        <LoadMore query={places} words="Show more places" />
      </Panel>
    </Section>
  );
}
