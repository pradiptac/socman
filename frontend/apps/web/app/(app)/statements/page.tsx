import { Statements } from "@/features/finance/statements";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Statements");

export default function Page() {
  return <Statements />;
}
