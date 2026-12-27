import { appleLinks } from "@/lib/store-apps";

export const dynamic = "force-dynamic"; // The setting is known only where it runs.

export function GET() {
  const links = appleLinks(process.env.IOS_APPS);
  return links ? Response.json(links) : new Response(null, { status: 404 });
}
