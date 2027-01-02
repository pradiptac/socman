import { Calendar } from "@/features/calendar/calendar";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Calendar");

export default function Page() {
  return <Calendar />;
}
