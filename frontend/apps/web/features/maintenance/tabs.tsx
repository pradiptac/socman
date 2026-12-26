"use client";

import { Tabs } from "@/components/tabs";
import { t } from "@/lib/language";
import { maintenanceScreens } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";

/** The screens of maintenance beside each other. Residents have only one, and see nothing here. */
export function MaintenanceTabs() {
  const { me } = useCurrent();
  return <Tabs label={t("Maintenance")} screens={maintenanceScreens(me)} />;
}
