"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { Toggle } from "@/components/toggle";
import { Button, FormError, Loaded, Panel } from "@/components/ui";
import { api, call, errorMessage } from "@/lib/api/client";
import { app, appCan, askApp } from "@/lib/app";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

import { appBrings, chooseHere, forgetReminder, turnOnApp } from "./app";

/** Null when this browser cannot show messages. On an iPhone it can only after it was installed. */
async function worker(): Promise<ServiceWorkerRegistration | null> {
  if (!("serviceWorker" in navigator) || !("PushManager" in window) || !("Notification" in window))
    return null;
  return (await navigator.serviceWorker.getRegistration()) ?? null;
}

class Refused extends Error {}

async function changeApp(user: string, on: boolean, until: string) {
  chooseHere(user, on);
  if (!on) {
    await call(api.DELETE("/push-device"));
    await forgetReminder();
  } else if (!(await turnOnApp(until))) {
    throw new Refused(
      t(
        "Your phone does not allow messages from CommunityOS. Allow them in its settings, and try again.",
      ),
    );
  }
}

const problem = (error: unknown) =>
  error instanceof Refused
    ? error.message
    : error instanceof DOMException
      ? t("This browser could not turn on messages. Try again, or use another browser.")
      : errorMessage(error);

/** Messages of all societies on the device that the person is using, until they sign out. */
export function DeviceMessages({
  urgentOnly,
  onUrgentOnly,
}: {
  urgentOnly: boolean;
  onUrgentOnly: (next: boolean) => void;
}) {
  const { me } = useCurrent();
  const client = useQueryClient();
  const query = useQuery({
    queryKey: ["push-device"],
    queryFn: async () => {
      const { data } = await call(api.GET("/push-device"));
      if (app()) {
        const possible = appBrings(data);
        return {
          possible,
          key: data.public_key,
          until: data.until,
          on: data.on && possible && (await askApp("messages.permission")) === "granted",
        };
      }
      const registration = await worker();
      return {
        possible: !!registration,
        key: data.public_key,
        until: data.until,
        // The person may have taken the permission back in the browser.
        on:
          data.on &&
          Notification.permission === "granted" &&
          !!(await registration?.pushManager.getSubscription()),
      };
    },
  });
  const change = useMutation({
    mutationFn: async ({ on, key, until }: { on: boolean; key: string; until: string }) => {
      if (app()) return changeApp(me.user.id, on, until);
      const registration = await worker();
      const before = await registration?.pushManager.getSubscription();
      if (!on) {
        await call(api.DELETE("/push-device"));
        await before?.unsubscribe();
        return;
      }
      if ((await Notification.requestPermission()) !== "granted") {
        throw new Refused(
          t(
            "Your browser does not allow messages from CommunityOS. Allow them in its settings for this site, and try again.",
          ),
        );
      }
      // One that another person left behind may have been made with another key.
      await before?.unsubscribe();
      const made = await registration!.pushManager.subscribe({
        userVisibleOnly: true,
        applicationServerKey: key,
      });
      const { endpoint = "", keys = {} } = made.toJSON();
      await call(
        api.PUT("/push-device", {
          body: { endpoint, p256dh: keys.p256dh ?? "", auth: keys.auth ?? "" },
        }),
      );
    },
    onSuccess: () => client.invalidateQueries({ queryKey: ["push-device"] }),
  });
  return (
    <Loaded query={query}>
      {({ possible, on, key, until }) => (
        <div className="space-y-3">
          <FormError message={change.error ? problem(change.error) : undefined} />
          {change.error instanceof Refused && appCan("settings") && (
            <Button onClick={() => void askApp("settings")}>
              {t("Open the settings of the phone")}
            </Button>
          )}
          <Panel className="divide-y divide-border">
            {!possible ? (
              <p className="px-4 py-3 text-muted-foreground">
                {app()
                  ? t("Messages in the app are not set up yet. You get them by email.")
                  : t(
                      "This browser cannot show messages. On an iPhone or iPad, first add CommunityOS to the home screen and open it from there.",
                    )}
              </p>
            ) : (
              <>
                <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3">
                  <p>
                    <span className="block font-medium">
                      {on
                        ? t("Messages show on this device")
                        : t("Messages do not show on this device")}
                    </span>
                    <span className="block text-sm text-muted-foreground">
                      {t(
                        "Also while CommunityOS is closed, for all your societies, until you sign out here. Do not turn it on for a device that others use.",
                      )}
                    </span>
                  </p>
                  <Button
                    busy={change.isPending}
                    disabled={me.context.read_only}
                    onClick={() => change.mutate({ on: !on, key, until })}
                  >
                    {on ? t("Turn off") : t("Turn on")}
                  </Button>
                </div>
                <Toggle
                  label={t("Only what is urgent")}
                  hint={t(
                    "From {society_name} you then get only visitors who wait, emergencies and bills that are 30 days late, on all your devices.",
                    { society_name: me.context.society_name },
                  )}
                  checked={urgentOnly}
                  disabled={me.context.read_only}
                  onChange={onUrgentOnly}
                />
              </>
            )}
          </Panel>
        </div>
      )}
    </Loaded>
  );
}
