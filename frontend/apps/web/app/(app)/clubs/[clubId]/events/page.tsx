import { Events } from "@/features/clubs/events";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Events and classes");

export default async function Page({ params }: PageProps<"/clubs/[clubId]/events">) {
  return <Events id={(await params).clubId} />;
}
