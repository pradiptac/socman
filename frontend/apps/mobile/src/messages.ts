import * as Notifications from "expo-notifications";
import { AndroidImportance } from "expo-notifications";
import { useEffect } from "react";
import { Platform } from "react-native";

import type { Permission } from "./bridge";
import { say } from "./words";

const reminder = "sign-in-ends";

// Also while the app is open: the person may be on another screen.
Notifications.setNotificationHandler({
  handleNotification: async () => ({
    shouldShowBanner: true,
    shouldShowList: true,
    shouldPlaySound: true,
    shouldSetBadge: false,
  }),
});

/** Android keeps the sound that a person chose for each of these. The server names them in push/apps.go. */
export async function prepareMessages() {
  if (Platform.OS !== "android") return;
  await Notifications.setNotificationChannelAsync("urgent", {
    name: say.urgent,
    importance: AndroidImportance.MAX,
    vibrationPattern: [0, 400, 200, 400],
  });
  await Notifications.setNotificationChannelAsync("usual", {
    name: say.usual,
    importance: AndroidImportance.DEFAULT,
  });
}

const permission = ({
  granted,
  canAskAgain,
}: {
  granted: boolean;
  canAskAgain: boolean;
}): Permission => (granted ? "granted" : canAskAgain ? "undetermined" : "denied");

export const messagePermission = async () => permission(await Notifications.getPermissionsAsync());

export async function messageToken(): Promise<string | null> {
  let now = await messagePermission();
  if (now === "undetermined") now = permission(await Notifications.requestPermissionsAsync());
  if (now !== "granted") return null;
  return String((await Notifications.getDevicePushTokenAsync()).data);
}

/** A message of the phone itself, for when the server cannot send one any more. */
export async function remind(at?: string, title?: string, text?: string) {
  await Notifications.cancelScheduledNotificationAsync(reminder);
  const date = new Date(at ?? "");
  if (!text || Number.isNaN(date.getTime()) || date.getTime() < Date.now()) return;
  await Notifications.scheduleNotificationAsync({
    identifier: reminder,
    content: { title, body: text, data: { path: "/" } },
    trigger: {
      type: Notifications.SchedulableTriggerInputTypes.DATE,
      date,
      channelId: "usual",
    },
  });
}

const pathOf = (response: Notifications.NotificationResponse | null): unknown => {
  const { content, trigger } = response?.notification.request ?? {};
  // On an iPhone the message as Apple brought it is in the trigger.
  const brought = trigger && "payload" in trigger ? trigger.payload : undefined;
  return content?.data?.path ?? (brought?.body as { path?: unknown } | undefined)?.path;
};

/** Opens the screen of a message that was pressed, also when that started the app. */
export function usePressedMessage(open: (path: unknown) => void) {
  const pressed = Notifications.useLastNotificationResponse();
  useEffect(() => {
    if (!pressed) return;
    open(pathOf(pressed));
    Notifications.clearLastNotificationResponse();
  }, [pressed, open]);
}
