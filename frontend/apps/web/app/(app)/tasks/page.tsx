import { Tasks } from "@/features/tasks/tasks";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Tasks");

export default function Page() {
  return <Tasks />;
}
