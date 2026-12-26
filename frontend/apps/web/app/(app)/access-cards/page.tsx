import { AccessCards } from "@/features/devices/cards";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Gate cards");

export default function Page() {
  return <AccessCards />;
}
