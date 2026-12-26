import { VendorDetails } from "@/features/purchasing/vendor";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Vendor");

export default async function Page({ params }: PageProps<"/purchasing/vendors/[vendorId]">) {
  return <VendorDetails id={(await params).vendorId} />;
}
