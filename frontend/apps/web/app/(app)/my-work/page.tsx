import { MyWork } from "@/features/staff/my-work";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("My work");

export default function Page() {
  return <MyWork />;
}
