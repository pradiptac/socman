import { GateLog } from "@/features/gate/gate-log";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Gate log");

export default function Page() {
  return <GateLog />;
}
