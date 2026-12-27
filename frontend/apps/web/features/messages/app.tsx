"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";

import { Button, FormError, Panel } from "@/components/ui";
import { api, call, errorMessage, type PushDevice } from "@/lib/api/client";
import { app, appCan, askApp } from "@/lib/app";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

/**
 * What this person chose on this phone, undefined before they did. A phone may allow messages without asking, and
 * more than one person may sign in on it, so its own permission is no answer.
 */
const place = (user: string) => `messages-here:${user}`;
export const chooseHere = (user: string, on: boolean) => {
  try {
    localStorage.setItem(place(user), on ? "on" : "off");
  } catch {
    // Without storage it asks again another time.
  }
};
const chosenHere = (user: string) => {
  try {
    return localStorage.getItem(place(user)) ?? undefined;
  } catch {
    return undefined;
  }
};

export const appBrings = (device: PushDevice) =>
  appCan("messages.token") && device.apps.includes(app()!.service);

/** False if the person does not allow messages in the settings of the phone. */
export async function turnOnApp(until: string): Promise<boolean> {
  const token = await askApp("messages.token");
  if (!token) return false;
  await call(api.PUT("/push-device/app", { body: { service: app()!.service, token } }));
  // The sign-in ends by itself one day. Nobody could say so then but the phone.
  await askApp("messages.reminder", {
    at: until,
    title: t("Sign in again"),
    text: t("Your sign-in has ended, so this phone gets no more messages."),
  });
  return true;
}

export const forgetReminder = async () => {
  if (appCan("messages.reminder")) await askApp("messages.reminder", {});
};

/** In the app: keeps the messages of this phone going, and offers them to those who were never asked. */
export function AppMessages({ offer }: { offer: boolean }) {
  const { me } = useCurrent();
  const client = useQueryClient();
  const key = ["app-messages", me.user.id];
  const wanted = me.context.kind === "society" && !me.context.read_only;
  const query = useQuery({
    queryKey: key,
    enabled: wanted && appCan("messages.token"),
    staleTime: Infinity,
    queryFn: async () => {
      const { data } = await call(api.GET("/push-device"));
      const permission = await askApp("messages.permission");
      return { ...data, permission, possible: appBrings(data), chosen: chosenHere(me.user.id) };
    },
  });
  const turnOn = useMutation({
    mutationFn: (until: string) => turnOnApp(until),
    onSuccess: (on) => {
      chooseHere(me.user.id, on);
      void client.invalidateQueries({ queryKey: key });
      void client.invalidateQueries({ queryKey: ["push-device"] });
    },
  });
  const { mutate } = turnOn;
  const now = query.data;
  const until = now?.until;
  const again = !!now && now.possible && now.chosen === "on" && now.permission === "granted";
  // At each start, because the phone may have a new token, and after each sign-in.
  useEffect(() => {
    if (again && until) mutate(until);
  }, [again, until, mutate]);

  if (!offer || !now || !now.possible || now.chosen || now.permission === "denied") return null;
  return (
    <Panel className="space-y-3 p-4">
      <div>
        <h2 className="font-semibold">{t("Get messages on this phone")}</h2>
        <p className="text-muted-foreground">
          {t(
            "When a visitor waits, a parcel arrives or the society has news, also while the app is closed.",
          )}
        </p>
      </div>
      <FormError message={turnOn.error ? errorMessage(turnOn.error) : undefined} />
      <div className="flex flex-wrap gap-3">
        <Button variant="primary" busy={turnOn.isPending} onClick={() => mutate(now.until)}>
          {t("Turn on")}
        </Button>
        <Button
          onClick={() => {
            chooseHere(me.user.id, false);
            void client.invalidateQueries({ queryKey: key });
          }}
        >
          {t("Not now")}
        </Button>
      </div>
    </Panel>
  );
}
