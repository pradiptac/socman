import { HelperPay } from "@/features/visitors/helper-pay";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Pay of household help");

export default async function Page({ params }: PageProps<"/helper-pay/[engagementId]">) {
  return <HelperPay id={(await params).engagementId} />;
}
