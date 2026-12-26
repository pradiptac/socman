import { RetentionPeriods } from "@/features/documents/retention";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("How long records are kept");

export default function Page() {
  return <RetentionPeriods />;
}
