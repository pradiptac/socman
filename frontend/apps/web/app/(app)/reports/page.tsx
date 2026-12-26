import { Reports } from "@/features/reports/reports";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Reports");

export default function Page() {
  return <Reports />;
}
