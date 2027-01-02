import { MyReports } from "@/features/problems/report";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Your reports");

export default function Page() {
  return <MyReports />;
}
