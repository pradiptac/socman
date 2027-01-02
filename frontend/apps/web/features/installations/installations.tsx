"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { Checks, Done, FormDialog, Input, Select, TextArea, type Form } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Facts,
  Loaded,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { usePlans } from "@/features/subscription/pricing";
import { listed } from "@/features/subscription/words";
import { api, call, type Installation, type PlanCatalogue } from "@/lib/api/client";
import { chosen, day, optionalText, text, wholeNumber } from "@/lib/forms";
import { formatDay, today } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

const states: Record<Installation["status"], string> = {
  get planned() {
    return t("Planned");
  },
  get running() {
    return t("Running");
  },
  get retired() {
    return t("No longer runs");
  },
};
const upgradeWords: Record<Installation["upgrades"], string> = {
  get each_release() {
    return t("With each release");
  },
  get on_request() {
    return t("When the customer asks");
  },
};

type Open = { name: "add" } | { name: "change" | "release"; of: Installation };

/** Customers with a system of their own. The same release runs there; this is our record of it. */
export function Installations() {
  const { can } = useCurrent();
  const manages = can("platform.installation.manage");
  const plans = usePlans();
  const here = useQuery({
    queryKey: ["manifest"],
    queryFn: async () => (await call(api.GET("/platform/manifest"))).data,
  });
  const installations = useQuery({
    queryKey: ["installations"],
    queryFn: async () => (await call(api.GET("/platform/installations"))).data,
  });
  const { open, done, show, close, finish } = useDialogs<Open>();
  return (
    <>
      <PageHeader
        title={t("Installations")}
        intro={t(
          "Customers who asked for a system of their own. Each runs the same release as this one, with its own database, files and keys.",
        )}
        action={
          manages && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              {t("Add installation")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={plans}>
        {({ modules }) => {
          const names = (codes: string[]) =>
            listed(modules.filter((m) => !m.always && codes.includes(m.code)).map((m) => m.name));
          return (
            <div className="space-y-10">
              <Section title={t("This installation")}>
                <Loaded query={here}>
                  {(m) => (
                    <Panel className="p-6">
                      <Facts
                        items={[
                          [t("Release"), m.release],
                          [t("Database version"), String(m.schema_version)],
                          [
                            t("Kind"),
                            m.kind === "shared" ? t("For all customers") : t("For one customer"),
                          ],
                          ...(m.kind === "dedicated"
                            ? ([[t("Includes"), names(m.modules) || t("The basics")]] as [
                                string,
                                string,
                              ][])
                            : []),
                        ]}
                      />
                    </Panel>
                  )}
                </Loaded>
              </Section>
              <Loaded query={installations}>
                {(rows) =>
                  rows.length === 0 ? (
                    <Panel>
                      <Empty>{t("No customer has a system of their own.")}</Empty>
                    </Panel>
                  ) : (
                    rows.map((i) => (
                      <Section
                        key={i.id}
                        title={i.name}
                        action={
                          manages &&
                          i.status !== "retired" && (
                            <>
                              <Button onClick={() => show({ name: "release", of: i })}>
                                {t("Enter a release")}
                                <span className="sr-only">
                                  {" "}
                                  {t("for {name}", { name: i.name })}
                                </span>
                              </Button>
                              <Button onClick={() => show({ name: "change", of: i })}>
                                {t("Change")}
                                <span className="sr-only"> {i.name}</span>
                              </Button>
                            </>
                          )
                        }
                      >
                        <Entry of={i} parts={names(i.modules) || t("The basics")} />
                      </Section>
                    ))
                  )
                }
              </Loaded>
              {open?.name === "add" && (
                <AddInstallation
                  modules={modules}
                  onClose={close}
                  onDone={(name) =>
                    finish(
                      t("{name} was added. Set it up as the written procedure says.", { name }),
                    )
                  }
                />
              )}
              {open?.name === "change" && (
                <ChangeInstallation
                  of={open.of}
                  modules={modules}
                  onClose={close}
                  onDone={(name) => finish(t("{name} was changed.", { name }))}
                />
              )}
            </div>
          );
        }}
      </Loaded>
      {open?.name === "release" && (
        <EnterRelease
          of={open.of}
          onClose={close}
          onDone={() => finish(t("The release of {name} was entered.", { name: open.of.name }))}
        />
      )}
    </>
  );
}

function Entry({ of: i, parts }: { of: Installation; parts: string }) {
  const [latest] = i.releases;
  return (
    <Panel>
      <div className="space-y-4 p-6">
        <div className="flex flex-wrap items-center gap-3">
          <a href={i.web_address} className="link break-all" rel="noreferrer" target="_blank">
            {i.web_address.replace("https://", "")}
          </a>
          <Badge attention={i.status === "planned"}>{states[i.status]}</Badge>
        </div>
        <Facts
          items={[
            [t("Customer"), i.tenant_name],
            [t("Release"), latest?.release ?? t("None yet")],
            [t("Region"), i.region],
            [t("Upgrades"), upgradeWords[i.upgrades]],
            [
              t("Backups are kept"),
              t("{keep_backups_days} days", { keep_backups_days: i.keep_backups_days }),
            ],
            [t("Includes"), parts],
          ]}
        />
        {i.note && <Prose>{i.note}</Prose>}
      </div>
      {i.releases.length > 0 && (
        <table className="table border-t border-border">
          <caption className="sr-only">{t("Releases of {name}", { name: i.name })}</caption>
          <thead>
            <tr>
              <th scope="col">{t("Release")}</th>
              <th scope="col">{t("Database version")}</th>
              <th scope="col">{t("Installed")}</th>
              <th scope="col">{t("Note")}</th>
            </tr>
          </thead>
          <tbody>
            {i.releases.map((r, n) => (
              <tr key={n}>
                <td className="font-semibold">{r.release}</td>
                <td data-label={t("Database version")}>{r.schema_version}</td>
                <td data-label={t("Installed")}>
                  {t("{installed_on} by {by_name}", {
                    installed_on: formatDay(r.installed_on),
                    by_name: r.by_name,
                  })}
                </td>
                <td data-label={t("Note")}>{r.note ?? t("None")}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Panel>
  );
}

const fields = {
  name: text(120),
  web_address: text(200),
  region: text(80),
  modules: z.array(z.string()),
  upgrades: z.enum(["each_release", "on_request"]),
  keep_backups_days: wholeNumber(3650),
  note: optionalText(1000),
};
type Fields = {
  name: string;
  web_address: string;
  region: string;
  modules: string[];
  upgrades: "each_release" | "on_request";
  keep_backups_days: string;
  note: string;
};

function DetailFields<T extends Fields>({
  form: typed,
  modules,
}: {
  form: Form<T>;
  modules: PlanCatalogue["modules"];
}) {
  const form = typed as unknown as Form<Fields>;
  return (
    <>
      <Input form={form} name="name" label={t("Name")} />
      <Input
        form={form}
        name="web_address"
        label={t("Web address")}
        hint={t("Such as https://community.example.com")}
        inputMode="url"
      />
      <Input
        form={form}
        name="region"
        label={t("Region")}
        hint={t("Where its data lies, such as Mumbai.")}
      />
      <Checks
        form={form}
        name="modules"
        label={t("Includes")}
        options={modules.filter((m) => !m.always).map((m) => [m.code, m.name])}
      />
      <Select
        form={form}
        name="upgrades"
        label={t("It is upgraded")}
        options={[
          ["each_release", upgradeWords.each_release],
          ["on_request", upgradeWords.on_request],
        ]}
      />
      <Input
        form={form}
        name="keep_backups_days"
        label={t("Days to keep backups")}
        inputMode="numeric"
      />
      <TextArea
        form={form}
        name="note"
        label={t("Note")}
        hint={t("Never write passwords or keys here.")}
        rows={3}
      />
    </>
  );
}

function AddInstallation({
  modules,
  onClose,
  onDone,
}: {
  modules: PlanCatalogue["modules"];
  onClose: () => void;
  onDone: (name: string) => Promise<unknown>;
}) {
  const tenants = usePages(["tenants"], (cursor) =>
    call(api.GET("/platform/tenants", { params: { query: { cursor } } })),
  );
  if (!tenants.data) return null;
  return (
    <FormDialog
      title={t("Add installation")}
      schema={addForm}
      defaults={{
        tenant_id: "",
        name: "",
        web_address: "",
        region: "",
        modules: [],
        upgrades: "each_release",
        keep_backups_days: "30",
        note: "",
      }}
      save={t("Add installation")}
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/platform/installations", { body }));
        await onDone(body.name);
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="tenant_id"
            label={t("Customer")}
            empty={t("Choose a customer")}
            options={tenants.data.map((t) => [t.id, t.name])}
          />
          {tenants.hasNextPage && (
            <Button
              variant="quiet"
              busy={tenants.isFetchingNextPage}
              onClick={() => tenants.fetchNextPage()}
            >
              {t("Show more customers")}
            </Button>
          )}
          <DetailFields form={form} modules={modules} />
        </>
      )}
    </FormDialog>
  );
}
const addForm = z.object({ tenant_id: chosen(say("Choose a customer.")), ...fields });

const changeForm = z.object({ ...fields, status: z.enum(["planned", "running", "retired"]) });

function ChangeInstallation({
  of: i,
  modules,
  onClose,
  onDone,
}: {
  of: Installation;
  modules: PlanCatalogue["modules"];
  onClose: () => void;
  onDone: (name: string) => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={t("Change {name}", { name: i.name })}
      schema={changeForm}
      defaults={{
        name: i.name,
        web_address: i.web_address,
        region: i.region,
        modules: i.modules,
        upgrades: i.upgrades,
        keep_backups_days: String(i.keep_backups_days),
        note: i.note ?? "",
        status: i.status,
      }}
      save={t("Save changes")}
      onClose={onClose}
      onSave={async (values) => {
        await call(
          api.PATCH("/platform/installations/{installationId}", {
            params: { path: { installationId: i.id } },
            body: { ...values, version: i.version },
          }),
        );
        await onDone(values.name);
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="status"
            label={t("State")}
            options={Object.entries(states) as [string, string][]}
          />
          <DetailFields form={form} modules={modules} />
          <p className="text-sm text-muted-foreground">
            {t("This changes our record only. What runs there is changed on its own server.")}
          </p>
        </>
      )}
    </FormDialog>
  );
}

const releaseForm = z.object({
  release: text(80),
  schema_version: wholeNumber(100000),
  installed_on: day,
  backup_checked: z.array(z.string()).refine((ticked) => ticked.length > 0, {
    error: () => t("Make a backup and try it before you upgrade."),
  }),
  note: optionalText(1000),
});

function EnterRelease({
  of: i,
  onClose,
  onDone,
}: {
  of: Installation;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={t("Release of {name}", { name: i.name })}
      schema={releaseForm}
      defaults={{
        release: "",
        schema_version: "",
        installed_on: today(),
        backup_checked: [],
        note: "",
      }}
      save={t("Enter release")}
      onClose={onClose}
      onSave={async (values) => {
        await call(
          api.POST("/platform/installations/{installationId}/releases", {
            params: { path: { installationId: i.id } },
            body: { ...values, backup_checked: true },
          }),
        );
        await onDone();
      }}
    >
      {(form) => (
        <>
          <p>{t("Copy what the health check on that server shows after the upgrade.")}</p>
          <Input form={form} name="release" label={t("Release")} />
          <Input
            form={form}
            name="schema_version"
            label={t("Database version")}
            inputMode="numeric"
          />
          <Input form={form} name="installed_on" label={t("Installed on")} type="date" />
          <Checks
            form={form}
            name="backup_checked"
            label={t("Backup")}
            options={[["yes", t("A backup was made before, and it was tried")]]}
          />
          <TextArea form={form} name="note" label={t("Note")} rows={3} />
        </>
      )}
    </FormDialog>
  );
}
