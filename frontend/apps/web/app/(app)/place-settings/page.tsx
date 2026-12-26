import { Manage } from "@/features/places/manage";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Settings of shared places");

export default function Page() {
  return <Manage />;
}
