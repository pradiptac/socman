import type { Metadata } from "next";

import { VendorQuotation } from "@/features/purchasing/portal";

export const metadata: Metadata = { title: "Your price" };

export default async function Page({ params }: PageProps<"/vendor/quotations/[invitationId]">) {
  return <VendorQuotation id={(await params).invitationId} />;
}
