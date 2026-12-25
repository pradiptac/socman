import type { Metadata } from "next";

import { ResolutionDetails } from "@/features/governance/resolutions";

export const metadata: Metadata = { title: "Resolution" };

export default async function Page({ params }: PageProps<"/resolutions/[resolutionId]">) {
  return <ResolutionDetails id={(await params).resolutionId} />;
}
