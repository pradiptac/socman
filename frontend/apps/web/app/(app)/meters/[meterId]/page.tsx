import { MeterReadings } from "@/features/finance/meters";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Readings");

export default async function Page({ params }: PageProps<"/meters/[meterId]">) {
  return <MeterReadings id={(await params).meterId} />;
}
