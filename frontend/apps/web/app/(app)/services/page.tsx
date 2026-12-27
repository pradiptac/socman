import { Adverts } from "@/features/market/adverts";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Local services");

export default function Page() {
  return <Adverts list="services" />;
}
