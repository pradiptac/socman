import { Tabs } from "@/components/tabs";
import { useCurrent } from "@/lib/session";

export function DocumentTabs() {
  const { can } = useCurrent();
  return (
    <Tabs
      label="Documents"
      screens={[
        { href: "/documents", label: "Documents" },
        ...(can("documents.retention.manage")
          ? [{ href: "/retention", label: "How long records are kept" }]
          : []),
      ]}
    />
  );
}
