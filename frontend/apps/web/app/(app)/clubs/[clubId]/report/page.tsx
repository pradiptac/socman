import { Report } from "@/features/clubs/report";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Club report");

export default async function Page({ params }: PageProps<"/clubs/[clubId]/report">) {
  return <Report id={(await params).clubId} />;
}
