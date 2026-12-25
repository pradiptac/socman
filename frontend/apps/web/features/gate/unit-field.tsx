"use client";

import { useQuery } from "@tanstack/react-query";
import { useDeferredValue, useId, useState } from "react";

import { Button, Loaded } from "@/components/ui";
import { api, call, type GateUnit } from "@/lib/api/client";

/** Finds the unit that someone wants to go to, by its number or by a name. */
export function UnitField({
  gateId,
  error,
  value,
  onChange,
}: {
  gateId: string;
  error?: string;
  value: GateUnit | null;
  onChange: (unit: GateUnit | null) => void;
}) {
  const id = useId();
  const [typed, setTyped] = useState("");
  const search = useDeferredValue(typed.trim());
  const units = useQuery({
    queryKey: ["gate-units", gateId, search],
    queryFn: async () =>
      (
        await call(
          api.GET("/gates/{gateId}/units", { params: { path: { gateId }, query: { search } } }),
        )
      ).data,
    enabled: search !== "",
    placeholderData: (previous) => previous,
  });
  if (value) {
    return (
      <div>
        <p className="font-medium">Going to</p>
        <p className="flex flex-wrap items-center gap-x-4 rounded-md bg-wall px-3">
          <span className="font-semibold">{value.code}</span>
          <span>{value.host_names}</span>
          <Button autoFocus variant="quiet" onClick={() => onChange(null)}>
            Choose another unit
          </Button>
        </p>
      </div>
    );
  }
  return (
    <div className="space-y-1">
      <label htmlFor={id} className="block font-medium">
        Going to
      </label>
      <input
        id={id}
        type="search"
        autoComplete="off"
        placeholder="Unit number or name"
        className="control min-h-12"
        aria-invalid={!!error}
        aria-describedby={error && `${id}-error`}
        value={typed}
        onChange={(event) => setTyped(event.target.value)}
        // Enter would send the whole form.
        onKeyDown={(event) => event.key === "Enter" && event.preventDefault()}
      />
      {error && (
        <p id={`${id}-error`} className="text-sm font-medium text-danger">
          {error}
        </p>
      )}
      {search && (
        <Loaded query={units}>
          {(found) => (
            <ul
              aria-label="Units found"
              className="max-h-56 overflow-y-auto rounded-md border border-line"
            >
              {found.length === 0 && <li className="px-3 py-2 text-muted">No unit found.</li>}
              {found.map((unit) => (
                <li key={unit.id}>
                  <button
                    type="button"
                    className="flex min-h-12 w-full flex-wrap items-center gap-x-3 px-3 py-2 text-left hover:bg-wall"
                    onClick={() => onChange(unit)}
                  >
                    <span className="font-semibold">{unit.code}</span>
                    <span>{unit.host_names || "Nobody recorded"}</span>
                    <span className="text-sm text-muted">{unit.building_name}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </Loaded>
      )}
    </div>
  );
}
