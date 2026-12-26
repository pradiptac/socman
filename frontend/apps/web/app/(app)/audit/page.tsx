import { AuditTrail } from "@/features/audit/audit-trail";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Audit trail");

export default function Page() {
  return <AuditTrail />;
}
