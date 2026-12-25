import type { MetadataRoute } from "next";

export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "CommunityOS",
    short_name: "CommunityOS",
    description: "Notices, units and requests of your housing society.",
    id: "/",
    start_url: "/",
    scope: "/",
    display: "standalone",
    background_color: "#edf1f1",
    theme_color: "#14418b",
    icons: [
      { src: "/icons/icon-192.png", sizes: "192x192", type: "image/png" },
      { src: "/icons/icon-512.png", sizes: "512x512", type: "image/png" },
      { src: "/icons/maskable-512.png", sizes: "512x512", type: "image/png", purpose: "maskable" },
    ],
  };
}
