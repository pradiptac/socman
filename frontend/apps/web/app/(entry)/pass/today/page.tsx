import { DayPass } from "@/features/visitors/day-pass";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Your gate pass");

export default function Page() {
  return <DayPass />;
}
