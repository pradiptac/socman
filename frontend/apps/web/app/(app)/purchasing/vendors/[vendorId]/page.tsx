import type { Metadata } from "next";

import { VendorDetails } from "@/features/purchasing/vendor";

export const metadata: Metadata = { title: "Vendor" };

export default async function Page({ params }: PageProps<"/purchasing/vendors/[vendorId]">) {
  return <VendorDetails id={(await params).vendorId} />;
}
