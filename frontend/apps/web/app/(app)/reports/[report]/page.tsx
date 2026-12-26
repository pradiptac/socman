import type { Metadata } from "next";

import { ReportDetails } from "@/features/reports/reports";

export const metadata: Metadata = { title: "Report" };

export default async function Page({ params }: PageProps<"/reports/[report]">) {
  return <ReportDetails report={(await params).report} />;
}
