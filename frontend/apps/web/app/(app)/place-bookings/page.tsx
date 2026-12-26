import { Bookings } from "@/features/places/bookings";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Bookings");

export default function Page() {
  return <Bookings />;
}
