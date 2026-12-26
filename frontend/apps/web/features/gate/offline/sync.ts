"use client";

import { api, ApiError, call, type OfflineBundle, type OfflineEvent } from "@/lib/api/client";
import { t } from "@/lib/language";

import { bundleState } from "./rules";
import { open, sign } from "./seal";
import {
  addEvent,
  forgetDevice,
  forgetShift,
  keepPage,
  openShift,
  readDevice,
  removeEvents,
  saveBundle,
} from "./store";

export type DeviceStatus =
  | { kind: "none" }
  /** Registered for another gate than the one where the guard works. */
  | { kind: "elsewhere"; gateName: string }
  | { kind: "withdrawn" }
  | { kind: "ready"; until: string; toReview: number }
  | { kind: "problem"; message: string; unsent: number };

const atOnce = 200;

/** Sends what was recorded without a connection. The server ignores what it already has. */
async function send(): Promise<number> {
  const device = await readDevice();
  const shift = await openShift();
  let toReview = 0;
  if (!device || !shift) return toReview;
  for (let from = 0; from < shift.events.length; from += atOnce) {
    const events = shift.events.slice(from, from + atOnce);
    const body = await sign(device.pair.privateKey, {
      device_id: device.id,
      shift_id: shift.id,
      sent_at: new Date().toISOString(),
      events,
    });
    const { data } = await call(
      api.POST("/gate-devices/{deviceId}/sync", {
        params: { path: { deviceId: device.id } },
        body,
      }),
    );
    toReview += data.events.filter((event) => event.flag).length;
  }
  return toReview;
}

async function load(): Promise<string> {
  const device = (await readDevice())!;
  const body = await sign(device.pair.privateKey, {
    device_id: device.id,
    sent_at: new Date().toISOString(),
  });
  const { data } = await call(
    api.POST("/gate-devices/{deviceId}/bundle", {
      params: { path: { deviceId: device.id } },
      body,
    }),
  );
  const bundle = await open<OfflineBundle>(device.serverKey, data);
  await saveBundle(bundle);
  // The new bundle has everyone who came in. What was sent must not count twice.
  await removeEvents(((await openShift())?.events ?? []).map((event) => event.id));
  return bundle.expires_at;
}

const alone = <T>(work: () => Promise<T>): Promise<T> =>
  navigator.locks.request("communityos-gate", work) as Promise<T>;

/** Brings the server and the device up to date with each other. For a guard on shift. */
export const refreshDevice = (gateId: string): Promise<DeviceStatus> =>
  alone(async () => {
    const device = await readDevice();
    if (!device) return { kind: "none" };
    const here = device.gateId === gateId;
    try {
      const toReview = await send();
      if (!here) {
        await forgetShift();
        return { kind: "elsewhere", gateName: device.gateName };
      }
      const until = await load();
      await keepPage();
      return { kind: "ready", until, toReview };
    } catch (error) {
      const unsent = (await openShift())?.events.length ?? 0;
      if (error instanceof ApiError && error.status === 404) {
        // To someone who works at another gate the device looks as if it did not exist.
        if (!here) {
          const message = t(
            "Entries of {gateName} are waiting on this device. Someone who works there has to sign in here to send them.",
            { gateName: device.gateName },
          );
          return { kind: "problem", message, unsent };
        }
        await forgetDevice();
        return { kind: "withdrawn" };
      }
      const message =
        error instanceof ApiError ? error.message : t("This device could not store what it needs.");
      return { kind: "problem", message, unsent };
    }
  });

/** When a guard goes: sends what is left, and then keeps nothing about anybody. */
export const clearDevice = () =>
  alone(async () => {
    const device = await readDevice();
    if (!device) return;
    try {
      await send();
    } catch (error) {
      if (!(error instanceof ApiError && error.status === 404)) throw error;
      return; // Not theirs to send. What is stored stays encrypted until someone can.
    }
    await forgetShift();
  });

/** What the page for work without a connection starts with. Data that is out of date goes at once. */
export const openStored = () =>
  alone(async () => {
    const [device, shift] = [await readDevice(), await openShift()];
    if (shift && bundleState(shift.bundle, new Date()) === "over") {
      shift.bundle = { ...shift.bundle, passes: [], inside: [] };
      if (shift.events.length === 0) await forgetShift();
      else await saveBundle(shift.bundle);
    }
    return { device, shift };
  });

export const recordOffline = (event: OfflineEvent) => alone(() => addEvent(event));
