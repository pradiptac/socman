"use client";

import type { ReactNode } from "react";

import { OwnerChoice } from "@/components/owner-choice";
import { Tabs } from "@/components/tabs";
import { Loaded, PageHeader } from "@/components/ui";
import type { Workplace } from "@/lib/api/client";
import { t } from "@/lib/language";
import { staffScreens } from "@/lib/navigation";

import { useWorkplaces } from "./data";

/** `clubId` is that of the record on the screen, null for the society. Without it the reader chooses. */
export function StaffTabs({ clubId }: { clubId?: string | null }) {
  const { places, place, societyId, can } = useWorkplaces(clubId);
  if (!place) return null;
  return (
    <>
      <OwnerChoice
        label={t("Staff of")}
        societyId={societyId}
        owners={clubId === undefined ? places : [place]}
        value={place}
      />
      <Tabs label={t("Staff")} screens={staffScreens(can, place.leads)} />
    </>
  );
}

export function InWorkplace({
  title,
  children,
}: {
  title: string;
  children: (place: Workplace) => ReactNode;
}) {
  const { query, place } = useWorkplaces();
  return (
    <>
      <StaffTabs />
      <Loaded query={query}>
        {() =>
          place ? (
            children(place)
          ) : (
            <PageHeader title={title} intro={t("You do not look after any staff here.")} />
          )
        }
      </Loaded>
    </>
  );
}
