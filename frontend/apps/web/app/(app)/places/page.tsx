import { Places } from "@/features/places/places";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Shared places");

export default function Page() {
  return <Places />;
}
