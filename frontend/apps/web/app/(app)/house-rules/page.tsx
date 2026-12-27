import { HouseRules } from "@/features/house-rules/house-rules";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("House rules");

export default function Page() {
  return <HouseRules />;
}
