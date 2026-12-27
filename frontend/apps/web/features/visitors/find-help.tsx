"use client";

import { useMutation, useQuery } from "@tanstack/react-query";
import { Star } from "lucide-react";
import { useDeferredValue, useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Tick } from "@/components/forms";
import { Stars } from "@/components/stars";
import { Tabs } from "@/components/tabs";
import {
  Badge,
  Button,
  Dialog,
  DialogActions,
  Empty,
  FormError,
  Field,
  Loaded,
  PageHeader,
  Panel,
} from "@/components/ui";
import { helperKinds } from "@/features/gate/words";
import { choices } from "@/features/property/words";
import { api, call, errorMessage, type FoundHelper } from "@/lib/api/client";
import { optionalText } from "@/lib/forms";
import { count, t } from "@/lib/language";
import { helpScreens } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

type Home = FoundHelper["yours"][number];
type Open =
  | { name: "rate"; helper: FoundHelper; home: Home }
  | { name: "list" | "unlist"; helper: FoundHelper };

export function HelpTabs() {
  const { me } = useCurrent();
  return <Tabs label={t("Household help")} screens={helpScreens(me)} />;
}

export function FindHelp() {
  const { may, societyId } = useCurrent();
  const [kind, setKind] = useState<FoundHelper["kind"] | "">("");
  const [typed, setTyped] = useState("");
  const search = useDeferredValue(typed.trim());
  const helpers = useQuery({
    queryKey: ["find-help", societyId, kind, search],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/helper-search", {
            params: { path: { societyId }, query: { kind: kind || undefined, search } },
          }),
        )
      ).data,
  });
  const { open, done, show, close, finish } = useDialogs<Open>();
  const rates = may("security.helper.rate");
  const lists = may("security.helper.list");
  return (
    <>
      <HelpTabs />
      <PageHeader
        title={t("Find someone")}
        intro={
          lists
            ? t(
                "Ask people who work here whether homes may find them. Only those who agreed are shown to residents.",
              )
            : t("People who already work in this society and agreed that you can find them.")
        }
      />
      <Done message={done} />
      <div className="mb-4 flex flex-wrap items-end gap-4">
        <Field label={t("Work")}>
          {(props) => (
            <select
              {...props}
              value={kind}
              onChange={(event) => setKind(event.target.value as typeof kind)}
            >
              <option value="">{t("All of them")}</option>
              {choices(helperKinds).map(([code, words]) => (
                <option key={code} value={code}>
                  {words}
                </option>
              ))}
            </select>
          )}
        </Field>
        <Field label={t("Find")}>
          {(props) => (
            <input
              type="search"
              {...props}
              value={typed}
              onChange={(event) => setTyped(event.target.value)}
            />
          )}
        </Field>
      </div>
      <Loaded query={helpers}>
        {({ items, more }) => (
          <Panel>
            {items.length === 0 && (
              <Empty>
                {search || kind ? t("Nothing fits.") : t("Nobody has agreed to be found yet.")}
              </Empty>
            )}
            <ul className="divide-y divide-border">
              {items.map((helper) => (
                <li key={helper.id} className="space-y-2 px-4 py-4 sm:px-6">
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <span className="text-lg font-medium break-words">{helper.name}</span>
                    {!helper.listed && <Badge>{t("Not shown to others")}</Badge>}
                  </div>
                  <p>
                    {helperKinds[helper.kind]}
                    {helper.free_times &&
                      `. ${t("Has time: {times}", { times: helper.free_times })}`}
                  </p>
                  {helper.listed && (
                    <p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-muted-foreground">
                      {helper.stars !== null ? (
                        <span className="flex items-center gap-1.5">
                          <Star aria-hidden className="size-4 fill-warning text-foreground" />
                          {t("{stars} of 5 stars from at least {homes}", {
                            stars: helper.stars.toFixed(1),
                            homes: count(helper.ratings ?? 0, "home", "homes"),
                          })}
                        </span>
                      ) : (
                        <span>{t("Not enough ratings yet")}</span>
                      )}
                      {helper.homes !== null && (
                        <span>
                          {t("Works in {homes}", { homes: count(helper.homes, "home", "homes") })}
                        </span>
                      )}
                      {helper.phone && (
                        <a className="link" href={`tel:${helper.phone.replace(/[^\d+]/g, "")}`}>
                          {helper.phone}
                        </a>
                      )}
                    </p>
                  )}
                  <div className="-ml-3 flex flex-wrap">
                    {rates &&
                      helper.yours.map((home) => (
                        <Button
                          key={home.unit_id}
                          variant="quiet"
                          onClick={() => show({ name: "rate", helper, home })}
                        >
                          {home.stars === null
                            ? t("Rate {name} for {unit_code}", {
                                name: helper.name,
                                unit_code: home.unit_code,
                              })
                            : t("{unit_code} gave {name} {stars} of 5 stars. Change it", {
                                unit_code: home.unit_code,
                                name: helper.name,
                                stars: home.stars,
                              })}
                        </Button>
                      ))}
                    {lists && (
                      <Button variant="quiet" onClick={() => show({ name: "list", helper })}>
                        {helper.listed ? t("Ask again") : t("Agrees to be found")}
                        <span className="sr-only"> {helper.name}</span>
                      </Button>
                    )}
                    {lists && helper.listed && (
                      <Button variant="quiet" onClick={() => show({ name: "unlist", helper })}>
                        {t("No longer show")}
                        <span className="sr-only"> {helper.name}</span>
                      </Button>
                    )}
                  </div>
                </li>
              ))}
            </ul>
            {more && (
              <p className="border-t border-border px-4 py-3 text-muted-foreground">
                {t("There are more. Choose the work or type a name.")}
              </p>
            )}
          </Panel>
        )}
      </Loaded>
      {open?.name === "rate" && (
        <Rate
          helper={open.helper}
          home={open.home}
          onClose={close}
          onDone={() => finish(t("Your rating was saved."))}
        />
      )}
      {open?.name === "list" && (
        <FormDialog
          title={t("Does {name} agree?", { name: open.helper.name })}
          schema={listing}
          defaults={{ free_times: open.helper.free_times ?? "", shows_phone: !!open.helper.phone }}
          save={t("Yes, they agree")}
          onClose={close}
          onSave={async (body) => {
            await call(
              api.PUT("/helpers/{helperId}/listing", {
                params: { path: { helperId: open.helper.id } },
                body,
              }),
            );
            await finish(t("Homes can find {name} now.", { name: open.helper.name }));
          }}
        >
          {(form) => (
            <>
              <p>
                {t(
                  "Read this to them: “All homes here can see your name, your work, in how many homes you work, and how many stars you got. You can say no, and change your mind at any time. We ask again after a year.”",
                )}
              </p>
              <Input
                form={form}
                name="free_times"
                label={t("When they have time (optional)")}
                hint={t("Such as: weekday mornings.")}
              />
              {open.helper.has_phone && (
                <Tick
                  form={form}
                  name="shows_phone"
                  label={t("They also want their number shown")}
                />
              )}
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "unlist" && (
        <ActionDialog
          title={t("No longer show {name}?", { name: open.helper.name })}
          confirm={t("No longer show")}
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/helpers/{helperId}/listing", {
                params: { path: { helperId: open.helper.id } },
              }),
            );
            await finish(t("Other homes no longer find {name}.", { name: open.helper.name }));
          }}
        >
          <p>{t("The homes they work for still see them.")}</p>
        </ActionDialog>
      )}
    </>
  );
}

const listing = z.object({ free_times: optionalText(200), shows_phone: z.boolean() });

function Rate({
  helper,
  home,
  onClose,
  onDone,
}: {
  helper: FoundHelper;
  home: Home;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  const [stars, setStars] = useState(home.stars);
  const [missing, setMissing] = useState(false);
  const save = useMutation({
    mutationFn: async (chosen: number) => {
      await call(
        api.PUT("/helpers/{helperId}/rating", {
          params: { path: { helperId: helper.id } },
          body: { unit_id: home.unit_id, stars: chosen },
        }),
      );
      await onDone();
    },
  });
  return (
    <Dialog
      title={t("Rate {name} for {unit_code}", { name: helper.name, unit_code: home.unit_code })}
      onClose={onClose}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (stars === null) setMissing(true);
          else if (!save.isPending) save.mutate(stars);
        }}
      >
        <FormError message={save.error ? errorMessage(save.error) : undefined} />
        <fieldset className="space-y-2">
          <legend className="font-medium">{t("One star is the worst, five are the best.")}</legend>
          <Stars value={stars} onChange={setStars} />
          {missing && stars === null && (
            <p role="alert" className="text-sm font-medium text-destructive">
              {t("Choose from one to five stars.")}
            </p>
          )}
        </fieldset>
        <p className="text-sm text-muted-foreground">
          {t(
            "Others see only the average, and only once three homes have rated. Nobody sees what you gave, except your home.",
          )}
        </p>
        <DialogActions onCancel={onClose}>
          <Button type="submit" variant="primary" busy={save.isPending}>
            {t("Save")}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}
