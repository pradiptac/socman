import { AssetDetails } from "@/features/maintenance/asset-details";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Equipment");

export default async function Page({ params }: PageProps<"/equipment/[assetId]">) {
  return <AssetDetails id={(await params).assetId} />;
}
