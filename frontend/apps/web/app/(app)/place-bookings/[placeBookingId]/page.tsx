import { BookingDetails } from "@/features/places/booking";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Booking");

export default async function Page({ params }: PageProps<"/place-bookings/[placeBookingId]">) {
  const { placeBookingId } = await params;
  return <BookingDetails id={placeBookingId} />;
}
