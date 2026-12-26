import { Resolutions } from "@/features/governance/resolutions";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Resolutions");

export default function Page() {
  return <Resolutions />;
}
