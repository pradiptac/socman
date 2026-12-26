import { OfflineGate } from "@/features/gate/offline/offline-gate";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Gate without a connection");

/** Outside the signed-in screens: without a connection nobody can ask who is signed in. */
export default function Page() {
  return <OfflineGate />;
}
