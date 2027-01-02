import { Setup } from "@/features/setup/setup";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("First steps");

export default function Page() {
  return <Setup />;
}
