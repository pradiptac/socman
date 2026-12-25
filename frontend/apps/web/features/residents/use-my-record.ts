"use client";

import { useQuery } from "@tanstack/react-query";

import { api, call, type MyRecord } from "@/lib/api/client";
import { useCurrent } from "@/lib/session";

/** The person's own entry on the register of the active society. */
export function useMyRecord() {
  const { can, societyId } = useCurrent();
  return useQuery({
    queryKey: ["my-record", societyId],
    queryFn: async () => (await call(api.GET("/me/resident"))).data,
    enabled: can("resident.self.view"),
  });
}

/** What someone is to a unit today. */
export function relationTo(record: MyRecord | undefined, unitId: string) {
  const links = (record?.units ?? []).filter(
    (unit) => unit.unit_id === unitId && unit.verification_status === "verified",
  );
  return {
    owns: links.some((unit) => unit.relation === "owner"),
    livesHere: links.some((unit) => unit.relation !== "owner"),
  };
}

/** The units of a record without repeating one that someone both owns and lives in. */
export function unitChoices(units: MyRecord["units"]): [string, string][] {
  const live = units.filter((unit) => unit.current && unit.verification_status === "verified");
  return [...new Map(live.map((unit) => [unit.unit_id, unit.unit_code]))];
}
