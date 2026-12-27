import { androidLinks } from "@/lib/store-apps";

export const dynamic = "force-dynamic"; // The setting is known only where it runs.

export const GET = () => Response.json(androidLinks(process.env.ANDROID_APPS));
