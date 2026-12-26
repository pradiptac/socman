import { Recoveries } from "@/features/recovery/recovery";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Account recovery");

export default function Page() {
  return <Recoveries />;
}
