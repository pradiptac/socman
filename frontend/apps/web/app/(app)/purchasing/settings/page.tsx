import { PurchasingSettings } from "@/features/purchasing/settings";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Purchasing settings");

export default function Page() {
  return <PurchasingSettings />;
}
