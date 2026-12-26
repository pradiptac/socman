import { StaffSettings } from "@/features/staff/settings";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Staff settings");

export default function Page() {
  return <StaffSettings />;
}
