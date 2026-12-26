import { Documents } from "@/features/documents/documents";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Documents");

export default function Page() {
  return <Documents />;
}
