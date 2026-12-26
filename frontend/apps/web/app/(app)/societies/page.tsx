import { Societies } from "@/features/societies/societies";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Societies");

export default function Page() {
  return <Societies />;
}
