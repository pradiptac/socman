import { VendorQuotation } from "@/features/purchasing/portal";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Your price");

export default async function Page({ params }: PageProps<"/vendor/quotations/[invitationId]">) {
  return <VendorQuotation id={(await params).invitationId} />;
}
