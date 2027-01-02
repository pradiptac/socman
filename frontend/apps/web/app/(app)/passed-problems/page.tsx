import { PassedProblems } from "@/features/problems/passed";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Reports from societies");

export default function Page() {
  return <PassedProblems />;
}
