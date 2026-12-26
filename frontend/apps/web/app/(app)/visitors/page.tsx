import { Visitors } from "@/features/visitors/visitors";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Visitors");

export default function Page() {
  return <Visitors />;
}
