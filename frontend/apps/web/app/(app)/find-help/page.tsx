import { FindHelp } from "@/features/visitors/find-help";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Find someone");

export default function Page() {
  return <FindHelp />;
}
