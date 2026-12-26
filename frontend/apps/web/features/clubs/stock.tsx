"use client";

import { Store } from "@/features/maintenance/parts";

import { InClub, useMayIn } from "./frame";
import { useClub } from "./data";

export function ClubStock({ id }: { id: string }) {
  const may = useMayIn(useClub(id).data);
  return (
    <InClub id={id}>
      {(club) => (
        <Store
          title="Stock"
          intro={`What ${club.name} has in store. Orders that arrive are added by themselves; take out what was used.`}
          noun="thing"
          clubId={club.id}
          manages={may("maintenance.part.manage")}
        />
      )}
    </InClub>
  );
}
