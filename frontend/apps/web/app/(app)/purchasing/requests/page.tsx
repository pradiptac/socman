import { Requests } from "@/features/purchasing/requests";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Requests");

export default function Page() {
  return <Requests />;
}
