import { Roles } from "@/features/roles/roles";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Roles");

export default function Page() {
  return <Roles />;
}
