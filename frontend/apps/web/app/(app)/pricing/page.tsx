import { Pricing } from "@/features/subscription/pricing";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Plans and prices");

export default function Page() {
  return <Pricing />;
}
