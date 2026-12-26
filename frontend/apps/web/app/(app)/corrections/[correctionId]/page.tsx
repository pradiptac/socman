import { CorrectionDetails } from "@/features/finance/corrections";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Correction");

export default async function Page({ params }: PageProps<"/corrections/[correctionId]">) {
  return <CorrectionDetails id={(await params).correctionId} />;
}
