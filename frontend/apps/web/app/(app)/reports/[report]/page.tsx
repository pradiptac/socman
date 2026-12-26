import { ReportDetails } from "@/features/reports/reports";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Report");

export default async function Page({ params }: PageProps<"/reports/[report]">) {
  return <ReportDetails report={(await params).report} />;
}
