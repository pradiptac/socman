import { HandoverDetails } from "@/features/governance/handover";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Handing over");

export default async function Page({ params }: PageProps<"/handovers/[handoverId]">) {
  return <HandoverDetails id={(await params).handoverId} />;
}
