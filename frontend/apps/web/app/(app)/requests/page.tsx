import { Requests } from "@/features/household/requests";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Household requests");

export default function Page() {
  return <Requests />;
}
