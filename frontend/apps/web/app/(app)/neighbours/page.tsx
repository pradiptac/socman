import { Neighbours } from "@/features/residents/neighbours";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Neighbours");

export default function Page() {
  return <Neighbours />;
}
