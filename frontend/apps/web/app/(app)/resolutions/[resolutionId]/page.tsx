import { ResolutionDetails } from "@/features/governance/resolutions";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Resolution");

export default async function Page({ params }: PageProps<"/resolutions/[resolutionId]">) {
  return <ResolutionDetails id={(await params).resolutionId} />;
}
