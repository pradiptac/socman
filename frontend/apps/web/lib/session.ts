"use client";

import { useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { api, ApiError, call, type Me } from "@/lib/api/client";

export const meKey = ["me"];

/** `data` is null when nobody is signed in. */
export function useMe() {
  return useQuery({
    queryKey: meKey,
    queryFn: async (): Promise<Me | null> => {
      try {
        return (await call(api.GET("/me"))).data;
      } catch (error) {
        if (error instanceof ApiError && error.status === 401) return null;
        throw error;
      }
    },
  });
}

/** Whether the gate can be worked. A suspension does not stop it, but support staff only look. */
export const gateGoesOn = (me: Me) => !me.context.support_until;

const atGate = (permission: string) => /^(visitor|security|resident\.helper)\./.test(permission);

/** For screens inside the shell, which renders them only once the profile has loaded. */
export function useCurrent() {
  const { data } = useMe();
  if (!data) throw new Error("useCurrent needs a signed-in person");
  const can = (permission: string) => data.permissions.includes(permission);
  return {
    me: data,
    can,
    /** Like `can`, for what changes something. While the account is suspended only the gate goes on. */
    may: (permission: string) =>
      can(permission) && (!data.context.read_only || (gateGoesOn(data) && atGate(permission))),
    societyId: data.context.society_id ?? "",
  };
}

/** Drops everything read as the previous person or workspace. */
export function startAs(client: QueryClient, me: Me | null) {
  client.removeQueries({ predicate: (query) => query.queryKey[0] !== meKey[0] });
  client.setQueryData(meKey, me);
  announce();
}

export function useSignOut() {
  const client = useQueryClient();
  return async () => {
    await call(api.POST("/auth/logout"));
    startAs(client, null);
  };
}

/** After the account itself is gone. A full load, so that nothing read before stays in memory. */
export function leaveFor(path: string) {
  announce();
  window.location.replace(path);
}

// The workspace belongs to the session, which all tabs share. A tab still showing another society would
// act on the wrong one, so the others reload whenever one of them changes it.
const channelName = "communityos-session";
let channel: BroadcastChannel | undefined;

function announce() {
  channel?.postMessage("changed");
}

export function followOtherTabs() {
  channel = new BroadcastChannel(channelName);
  // A full load, not a route change: nothing read in the previous workspace may survive in memory.
  // eslint-disable-next-line @next/next/no-location-assign-relative-destination
  channel.onmessage = () => window.location.assign("/");
  return () => {
    channel?.close();
    channel = undefined;
  };
}
