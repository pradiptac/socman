import { Vendors } from "@/features/purchasing/vendors";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Vendors");

export default function Page() {
  return <Vendors />;
}
