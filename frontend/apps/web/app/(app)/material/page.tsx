import { Material } from "@/features/safety/material";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Things that leave");

export default function Page() {
  return <Material />;
}
