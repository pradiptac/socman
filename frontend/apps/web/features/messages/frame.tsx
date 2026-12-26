import { Tabs } from "@/components/tabs";
import { t } from "@/lib/language";
import { messageScreens } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";

export function MessageTabs() {
  const { can } = useCurrent();
  return <Tabs label={t("Messages")} screens={messageScreens(can)} />;
}
