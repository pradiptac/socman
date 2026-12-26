import { Entries } from "@/features/finance/entries";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Entries");

export default function Page() {
  return <Entries />;
}
