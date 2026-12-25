import type { Metadata } from "next";

import { AssetDetails } from "@/features/maintenance/asset-details";

export const metadata: Metadata = { title: "Equipment" };

export default async function Page({ params }: PageProps<"/equipment/[assetId]">) {
  return <AssetDetails id={(await params).assetId} />;
}
