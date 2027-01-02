import { TaskDetails } from "@/features/tasks/task";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Task");

export default async function Page({ params }: PageProps<"/tasks/[taskId]">) {
  return <TaskDetails id={(await params).taskId} />;
}
