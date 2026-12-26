import { Corrections } from "@/features/finance/corrections";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Corrections");

export default function Page() {
  return <Corrections />;
}
