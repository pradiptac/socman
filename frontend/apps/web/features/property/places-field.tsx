"use client";

import { X } from "lucide-react";
import { useState } from "react";

import { UnitPicker } from "@/features/finance/unit-picker";
import type { Notice } from "@/lib/api/client";
import { t } from "@/lib/language";

import { useBuildings } from "./use-buildings";

export type Places = NonNullable<Notice["places"]>;

/** Whole buildings and single units. None means the whole society. */
export function PlacesField({
  value,
  onChange,
}: {
  value: Places;
  onChange: (places: Places) => void;
}) {
  const buildings = useBuildings();
  const [some, setSome] = useState(value.length > 0);
  const without = (id: string) =>
    value.filter((place) => (place.building_id ?? place.unit_id) !== id);
  const units = value.filter((place) => place.unit_id);
  return (
    <fieldset className="space-y-3">
      <legend className="font-medium">{t("Where")}</legend>
      <div className="flex flex-wrap gap-x-6">
        {[
          { words: t("In the whole society"), chosen: false },
          { words: t("Only in some buildings or units"), chosen: true },
        ].map(({ words, chosen }) => (
          <label key={words} className="flex min-h-11 items-center gap-2">
            <input
              type="radio"
              className="size-5 accent-primary"
              checked={some === chosen}
              onChange={() => {
                setSome(chosen);
                if (!chosen) onChange([]);
              }}
            />
            {words}
          </label>
        ))}
      </div>
      {some && (
        <>
          <div className="flex flex-wrap gap-x-6">
            {buildings.data?.map((building) => (
              <label key={building.id} className="flex min-h-11 items-center gap-2">
                <input
                  type="checkbox"
                  className="size-5 accent-primary"
                  checked={value.some((place) => place.building_id === building.id)}
                  onChange={(event) =>
                    onChange(
                      event.target.checked
                        ? [
                            ...value,
                            { building_id: building.id, unit_id: null, name: building.name },
                          ]
                        : without(building.id),
                    )
                  }
                />
                {building.name}
              </label>
            ))}
          </div>
          {units.length > 0 && (
            <ul aria-label={t("Chosen units")} className="flex flex-wrap gap-2">
              {units.map((place) => (
                <li
                  key={place.unit_id}
                  className="flex items-center rounded-md bg-muted pl-3 font-semibold"
                >
                  {place.name}
                  <button
                    type="button"
                    className="grid size-11 place-items-center rounded-md hover:bg-accent"
                    onClick={() => onChange(without(place.unit_id ?? ""))}
                  >
                    <X aria-hidden className="size-4" />
                    <span className="sr-only">{t("Take {name} out", { name: place.name })}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
          <UnitPicker
            label={t("Add a unit")}
            value={null}
            onChange={(unit) =>
              unit &&
              onChange([
                ...without(unit.id),
                { building_id: null, unit_id: unit.id, name: unit.code },
              ])
            }
          />
        </>
      )}
    </fieldset>
  );
}
