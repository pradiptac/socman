import { Residents } from "@/features/residents/residents";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Residents");

export default function Page() {
  return <Residents />;
}
