"use client";

import { Tabs } from "@/components/tabs";
import { t } from "@/lib/language";
import { placeScreens } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";

export function PlaceTabs() {
  const { me } = useCurrent();
  return <Tabs label={t("Shared places")} screens={placeScreens(me)} />;
}
