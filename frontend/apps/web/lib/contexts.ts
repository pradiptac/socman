"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api, call, type Context, type ContextKind } from "@/lib/api/client";
import { t } from "@/lib/language";
import { startAs } from "@/lib/session";

export function contextLabel(context: Omit<Context, "kind"> & { kind: ContextKind }) {
  switch (context.kind) {
    case "platform":
      return { name: t("Platform"), detail: t("All customer accounts") };
    case "tenant":
      return { name: context.tenant_name, detail: t("All societies of this account") };
    case "society":
      return {
        name: context.society_name,
        detail: context.tenant_name === context.society_name ? undefined : context.tenant_name,
      };
    default:
      return { name: t("No workspace"), detail: undefined };
  }
}

export const contextKey = (c: Context) => `${c.kind}/${c.tenant_id}/${c.society_id}`;

export function useContexts() {
  return useQuery({
    queryKey: ["contexts"],
    queryFn: async () => (await call(api.GET("/me/contexts"))).data,
  });
}

export function useSwitchContext(onDone: () => void) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ kind, tenant_id, society_id }: Context) =>
      call(
        api.POST("/me/contexts/switch", {
          // "none" is never offered: it is not in the list of workspaces.
          body: { kind: kind as Exclude<ContextKind, "none">, tenant_id, society_id },
        }),
      ),
    onSuccess: ({ data }) => {
      startAs(client, data);
      onDone();
    },
  });
}
