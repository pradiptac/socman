"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";

import { Button, FormError } from "@/components/ui";
import { api, call, errorMessage } from "@/lib/api/client";
import { t } from "@/lib/language";

/** The two answers of a household to someone at the gate. */
export function Answer({
  visitId,
  name,
  onDone,
}: {
  visitId: string;
  name: string;
  onDone?: (message: string) => void;
}) {
  const client = useQueryClient();
  const answer = useMutation({
    mutationFn: async (yes: boolean) => {
      const request = { params: { path: { visitId } }, body: {} };
      await call(
        yes
          ? api.POST("/visits/{visitId}/approve", request)
          : api.POST("/visits/{visitId}/deny", request),
      );
      onDone?.(
        yes
          ? t("The gate lets {name} in.", { name })
          : t("The gate does not let {name} in.", { name }),
      );
    },
    onSettled: () => client.invalidateQueries(),
  });
  return (
    <div className="space-y-3">
      <FormError message={answer.error ? errorMessage(answer.error) : undefined} />
      <div className="flex flex-wrap gap-3">
        <Button
          variant="primary"
          className="min-h-14 flex-1 text-lg sm:flex-none"
          busy={answer.isPending}
          onClick={() => answer.mutate(true)}
        >
          {t("Let in")}
          <span className="sr-only"> {name}</span>
        </Button>
        <Button
          className="min-h-14 flex-1 text-lg sm:flex-none"
          busy={answer.isPending}
          onClick={() => answer.mutate(false)}
        >
          {t("Do not let in")}
          <span className="sr-only"> {name}</span>
        </Button>
      </div>
    </div>
  );
}
