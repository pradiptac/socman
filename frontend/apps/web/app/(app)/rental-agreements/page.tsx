import { RentedHomes } from "@/features/property/rented-homes";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Rental agreements");

export default function Page() {
  return <RentedHomes />;
}
