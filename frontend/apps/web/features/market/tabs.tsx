"use client";

import { Tabs } from "@/components/tabs";
import { t } from "@/lib/language";
import { marketScreens } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";

export function MarketTabs() {
  const { me } = useCurrent();
  return <Tabs label={t("Buy, sell and services")} screens={marketScreens(me)} />;
}
