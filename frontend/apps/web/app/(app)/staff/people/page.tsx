import { People } from "@/features/staff/people";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Staff");

export default function Page() {
  return <People />;
}
