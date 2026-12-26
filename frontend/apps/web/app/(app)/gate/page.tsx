import { GateScreen } from "@/features/gate/gate";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Gate");

export default function Page() {
  return <GateScreen />;
}
