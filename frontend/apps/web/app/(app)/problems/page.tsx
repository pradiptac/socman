import { Problems } from "@/features/problems/problems";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Reported problems");

export default function Page() {
  return <Problems />;
}
