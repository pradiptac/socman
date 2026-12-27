import { ReportedAdverts } from "@/features/market/reported";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Reported adverts");

export default function Page() {
  return <ReportedAdverts />;
}
