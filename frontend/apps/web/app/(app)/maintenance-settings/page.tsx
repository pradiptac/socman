import { Settings } from "@/features/maintenance/settings";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Maintenance settings");

export default function Page() {
  return <Settings />;
}
