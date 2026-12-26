"use client";

import { Plate } from "@/components/plate";
import { FormError, Loaded } from "@/components/ui";
import { errorMessage } from "@/lib/api/client";
import { contextKey, contextLabel, useContexts, useSwitchContext } from "@/lib/contexts";
import { t } from "@/lib/language";

export function WorkspaceList({ current, onDone }: { current?: string; onDone: () => void }) {
  const contexts = useContexts();
  const change = useSwitchContext(onDone);
  return (
    <Loaded query={contexts}>
      {(list) => (
        <div className="space-y-4">
          {change.error && <FormError message={errorMessage(change.error)} />}
          {list.length === 0 && (
            <p>
              {t(
                "You do not belong to any society yet. Ask the person who runs yours to add you, using the email address you signed in with.",
              )}
            </p>
          )}
          <ul className="space-y-3">
            {list.map((context) => {
              const key = contextKey(context);
              return (
                <li key={key} data-kind={context.kind}>
                  <button
                    type="button"
                    aria-current={key === current || undefined}
                    onClick={() => (key === current ? onDone() : change.mutate(context))}
                    className="block w-full rounded-lg text-lg hover:brightness-125"
                  >
                    <Plate {...contextLabel(context)} />
                  </button>
                </li>
              );
            })}
          </ul>
        </div>
      )}
    </Loaded>
  );
}
