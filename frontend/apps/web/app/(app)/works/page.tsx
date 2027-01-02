import { Works } from "@/features/works/works";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Renovation work");

export default function Page() {
  return <Works />;
}
