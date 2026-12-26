import { Plans } from "@/features/maintenance/plans";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Regular work");

export default function Page() {
  return <Plans />;
}
