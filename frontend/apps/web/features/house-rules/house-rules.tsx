"use client";

import { ActionDialog, Done } from "@/components/forms";
import { Button, Empty, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { api, call, type BlockedPerson } from "@/lib/api/client";
import { formatDate } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { useBlocked, useHouseRules } from "./data";
import { RulesText } from "./rules";

/** What everyone agreed to, and whom the reader does not want to hear from. */
export function HouseRules() {
  const { can, may } = useCurrent();
  const rules = useHouseRules();
  const blocks = can("community.advert.create");
  const blocked = useBlocked(blocks);
  const { open, done, show, close, finish } = useDialogs<{
    name: "unblock";
    person: BlockedPerson;
  }>();
  return (
    <>
      <PageHeader title={t("House rules")} />
      <Done message={done} />
      <div className="max-w-3xl space-y-10">
        <Loaded query={rules}>
          {(now) => (
            <Panel className="p-4 sm:p-6">
              <RulesText own={now.own} />
            </Panel>
          )}
        </Loaded>
        {blocks && (
          <Section title={t("People you blocked")}>
            <Loaded query={blocked}>
              {(people) => (
                <Panel>
                  {people.length === 0 && (
                    <Empty>
                      {t(
                        "You have blocked nobody. You can do it beside an advert, a conversation or a group notice.",
                      )}
                    </Empty>
                  )}
                  <ul className="divide-y divide-border">
                    {people.map((person) => (
                      <li
                        key={person.id}
                        className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 px-4 py-2"
                      >
                        <div>
                          <p className="font-medium">{person.name}</p>
                          <p className="text-sm text-muted-foreground">
                            {t("Blocked on {when}", { when: formatDate(person.created_at) })}
                          </p>
                        </div>
                        {may("community.advert.create") && (
                          <Button variant="quiet" onClick={() => show({ name: "unblock", person })}>
                            {t("Unblock")}
                            <span className="sr-only"> {person.name}</span>
                          </Button>
                        )}
                      </li>
                    ))}
                  </ul>
                </Panel>
              )}
            </Loaded>
          </Section>
        )}
      </div>
      {open && (
        <ActionDialog
          title={t("Unblock {name}?", { name: open.person.name })}
          confirm={t("Unblock")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/blocked-people/{blockedPersonId}", {
                params: { path: { blockedPersonId: open.person.id } },
              }),
            );
            await finish(t("{name} is no longer blocked.", { name: open.person.name }));
          }}
        >
          <p>{t("You see their adverts and group notices again, and they see your adverts.")}</p>
        </ActionDialog>
      )}
    </>
  );
}
