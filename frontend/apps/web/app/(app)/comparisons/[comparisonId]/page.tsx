import { Comparison } from "@/features/finance/bank";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Compare with the statement");

export default async function Page({ params }: PageProps<"/comparisons/[comparisonId]">) {
  return <Comparison id={(await params).comparisonId} />;
}
