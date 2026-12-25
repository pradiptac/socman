import type { Metadata } from "next";

import { BookingDetails } from "@/features/clubs/booking";

export const metadata: Metadata = { title: "Booking" };

export default async function Page({ params }: PageProps<"/bookings/[bookingId]">) {
  return <BookingDetails id={(await params).bookingId} />;
}
