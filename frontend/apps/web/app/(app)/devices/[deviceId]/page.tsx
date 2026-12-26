import { DeviceDetails } from "@/features/devices/device-details";
import { titled } from "@/lib/reader";

export const generateMetadata = titled("Device");

export default async function Page({ params }: PageProps<"/devices/[deviceId]">) {
  return <DeviceDetails id={(await params).deviceId} />;
}
