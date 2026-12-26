import { MyDetails } from "@/features/residents/my-details";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Your details");

export default function Page() {
  return <MyDetails />;
}
