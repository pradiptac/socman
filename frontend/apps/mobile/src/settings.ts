import Constants from "expo-constants";
import { Platform } from "react-native";

import { phone } from "../modules/phone";

import type { About, Ask } from "./bridge";

const extra = Constants.expoConfig?.extra as {
  address: string;
  kind: About["kind"];
  google: boolean;
};

export const home = extra.address;
export const isGuardApp = extra.kind === "guard";

const ownsPhone = isGuardApp && !!phone?.state().owner;
const messages: Ask[] = ["messages.permission", "messages.token", "messages.reminder"];
export const about: About = {
  kind: extra.kind,
  service: Platform.OS === "ios" ? "apns" : "fcm",
  can: [
    ...(Platform.OS === "ios" || extra.google ? messages : []),
    // A locked phone opens no other apps, so it can neither share nor print nor use a calendar.
    ...(ownsPhone ? [] : (["settings", "share", ...(phone ? ["print", "calendar"] : [])] as Ask[])),
  ],
};
