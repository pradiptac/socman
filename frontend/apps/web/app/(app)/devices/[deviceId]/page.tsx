import type { Metadata } from "next";

import { DeviceDetails } from "@/features/devices/device-details";

export const metadata: Metadata = { title: "Device" };

export default async function Page({ params }: PageProps<"/devices/[deviceId]">) {
  return <DeviceDetails id={(await params).deviceId} />;
}
