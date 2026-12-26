import { ClaimDetails } from "@/features/finance/claims";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Reported payment");

export default async function Page({ params }: PageProps<"/payment-reports/[paymentClaimId]">) {
  return <ClaimDetails id={(await params).paymentClaimId} />;
}
