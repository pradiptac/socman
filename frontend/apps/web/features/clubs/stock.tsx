"use client";

import { Store } from "@/features/maintenance/parts";
import { t } from "@/lib/language";

import { InClub, useMayIn } from "./frame";
import { useClub } from "./data";

export function ClubStock({ id }: { id: string }) {
  const may = useMayIn(useClub(id).data);
  return (
    <InClub id={id}>
      {(club) => (
        <Store
          title={t("Stock")}
          intro={t(
            "What {name} has in store. Orders that arrive are added by themselves; take out what was used.",
            { name: club.name },
          )}
          noun="thing"
          clubId={club.id}
          manages={may("maintenance.part.manage")}
        />
      )}
    </InClub>
  );
}
