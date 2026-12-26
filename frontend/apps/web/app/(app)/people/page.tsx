import { People } from "@/features/people/people";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("People");

export default function Page() {
  return <People />;
}
