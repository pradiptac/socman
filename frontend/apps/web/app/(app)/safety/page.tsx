import { Safety } from "@/features/safety/safety";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Safety");

export default function Page() {
  return <Safety />;
}
