import { RunDetails } from "@/features/finance/run";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Monthly bills");

export default async function Page({ params }: PageProps<"/billing/[runId]">) {
  return <RunDetails id={(await params).runId} />;
}
