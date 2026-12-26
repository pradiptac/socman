import { RequestDetails } from "@/features/household/request-details";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Household request");

export default async function Page({ params }: PageProps<"/requests/[moveRequestId]">) {
  return <RequestDetails id={(await params).moveRequestId} />;
}
