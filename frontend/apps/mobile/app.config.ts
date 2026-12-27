import type { ExpoConfig } from "expo/config";

import withGuardPhone from "./plugins/guard-phone.ts";

/*
 * One code, two apps. `APP=guard` builds the one for the gate, anything else the one for everybody.
 * See docs/operations/apps.md for all settings.
 */
const guard = process.env.APP === "guard";
const address = new URL(process.env.WEB_ADDRESS || "http://localhost:3000");
const secure = address.protocol === "https:";
const google = process.env.GOOGLE_SERVICES_FILE || undefined;

if (process.env.RELEASE && !secure) {
  throw new Error("WEB_ADDRESS must be the https address of the installation.");
}

// The stores never let an ID change. The owner has to agree to it before the first upload.
const id =
  (guard ? process.env.GUARD_APP_ID : process.env.APP_ID) ||
  (guard ? "app.communityos.gate" : "app.communityos.resident");

const camera = "To scan QR codes of visitors, passes and parcels, and to take photos that you add.";

const config: ExpoConfig = {
  name: guard ? "CommunityOS Gate" : "CommunityOS",
  slug: guard ? "communityos-gate" : "communityos",
  version: "1.0.0",
  // Guards use tablets too, which lie on a table.
  orientation: "default",
  icon: "./assets/icon.png",
  userInterfaceStyle: "light",
  platforms: guard ? ["android"] : ["android", "ios"],
  android: {
    package: id,
    versionCode: Number(process.env.BUILD_NUMBER || 1),
    // A copy in the account of the phone would hold the sign-in.
    allowBackup: false,
    googleServicesFile: google,
    adaptiveIcon: {
      foregroundImage: "./assets/icon-front.png",
      monochromeImage: "./assets/icon-front.png",
      backgroundColor: guard ? "#17242a" : "#14418b",
    },
    permissions: ["android.permission.CAMERA", "android.permission.POST_NOTIFICATIONS"],
    blockedPermissions: [
      "android.permission.RECORD_AUDIO",
      "android.permission.SYSTEM_ALERT_WINDOW",
      "android.permission.READ_EXTERNAL_STORAGE",
      "android.permission.WRITE_EXTERNAL_STORAGE",
      // A package brings these for numbers on icons and for advertising, which we do not use.
      "com.google.android.finsky.permission.BIND_GET_INSTALL_REFERRER_SERVICE",
      "com.sec.android.provider.badge.permission.READ",
      "com.sec.android.provider.badge.permission.WRITE",
      "com.htc.launcher.permission.READ_SETTINGS",
      "com.htc.launcher.permission.UPDATE_SHORTCUT",
      "com.sonyericsson.home.permission.BROADCAST_BADGE",
      "com.sonymobile.home.permission.PROVIDER_INSERT_BADGE",
      "com.anddoes.launcher.permission.UPDATE_COUNT",
      "com.majeur.launcher.permission.UPDATE_BADGE",
      "com.huawei.android.launcher.permission.CHANGE_BADGE",
      "com.huawei.android.launcher.permission.READ_SETTINGS",
      "com.huawei.android.launcher.permission.WRITE_SETTINGS",
      "android.permission.READ_APP_BADGE",
      "com.oppo.launcher.permission.READ_SETTINGS",
      "com.oppo.launcher.permission.WRITE_SETTINGS",
      "me.everything.badger.permission.BADGE_COUNT_READ",
      "me.everything.badger.permission.BADGE_COUNT_WRITE",
    ],
    // Links in emails open in the app, once the installation names it in /.well-known/assetlinks.json.
    intentFilters: secure
      ? [
          {
            action: "VIEW",
            autoVerify: true,
            data: [{ scheme: "https", host: address.host }],
            category: ["BROWSABLE", "DEFAULT"],
          },
        ]
      : undefined,
  },
  ios: {
    bundleIdentifier: id,
    buildNumber: process.env.BUILD_NUMBER || "1",
    supportsTablet: true,
    associatedDomains: secure ? [`applinks:${address.host}`] : undefined,
    infoPlist: {
      NSCameraUsageDescription: camera,
      NSPhotoLibraryUsageDescription: "To add photos that you choose.",
      ITSAppUsesNonExemptEncryption: false,
    },
  },
  plugins: [
    [
      "expo-build-properties",
      {
        android: {
          usesCleartextTraffic: !secure,
          enableMinifyInReleaseBuilds: true,
          enableShrinkResourcesInReleaseBuilds: true,
        },
      },
    ],
    [
      "expo-notifications",
      {
        icon: "./assets/icon-message.png",
        color: "#14418b",
        defaultChannel: "usual",
        mode: "production",
      },
    ],
    [
      "expo-splash-screen",
      { image: "./assets/icon-front.png", backgroundColor: "#14418b", imageWidth: 220 },
    ],
    "expo-localization",
  ],
  extra: {
    address: address.origin,
    kind: guard ? "guard" : "resident",
    // Without the file of the owner's account at Google, Android brings no messages.
    google: !!google,
  },
};

export default guard ? withGuardPhone(config) : config;
