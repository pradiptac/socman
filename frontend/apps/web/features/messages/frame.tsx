import { Tabs } from "@/components/tabs";
import { messageScreens } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";

export function MessageTabs() {
  const { can } = useCurrent();
  return <Tabs label="Messages" screens={messageScreens(can)} />;
}
