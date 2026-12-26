import { Tabs } from "@/components/tabs";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

export function DocumentTabs() {
  const { can } = useCurrent();
  return (
    <Tabs
      label={t("Documents")}
      screens={[
        { href: "/documents", label: t("Documents") },
        ...(can("documents.retention.manage")
          ? [{ href: "/retention", label: t("How long records are kept") }]
          : []),
      ]}
    />
  );
}
