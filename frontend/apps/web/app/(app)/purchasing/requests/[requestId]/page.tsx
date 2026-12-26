import { RequestDetails } from "@/features/purchasing/requests";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Request");

export default async function Page({ params }: PageProps<"/purchasing/requests/[requestId]">) {
  return <RequestDetails id={(await params).requestId} />;
}
