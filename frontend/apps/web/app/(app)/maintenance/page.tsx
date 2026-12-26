import { Tickets } from "@/features/maintenance/tickets";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Maintenance requests");

export default function Page() {
  return <Tickets />;
}
