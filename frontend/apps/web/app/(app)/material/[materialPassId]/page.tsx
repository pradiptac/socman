import { MaterialDetails } from "@/features/safety/material-details";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Things that leave");

export default async function Page({ params }: PageProps<"/material/[materialPassId]">) {
  return <MaterialDetails id={(await params).materialPassId} />;
}
