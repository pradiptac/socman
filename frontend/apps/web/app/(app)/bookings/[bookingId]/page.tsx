import { BookingDetails } from "@/features/clubs/booking";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Booking");

export default async function Page({ params }: PageProps<"/bookings/[bookingId]">) {
  return <BookingDetails id={(await params).bookingId} />;
}
