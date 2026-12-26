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
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

const states: Record<Installation["status"], string> = {
  planned: "Planned",
  running: "Running",
  retired: "No longer runs",
};
const upgradeWords: Record<Installation["upgrades"], string> = {
  each_release: "With each release",
  on_request: "When the customer asks",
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
        title="Installations"
        intro="Customers who asked for a system of their own. Each runs the same release as this one, with its own database, files and keys."
        action={
          manages && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              Add installation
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
              <Section title="This installation">
                <Loaded query={here}>
                  {(m) => (
                    <Panel className="p-6">
                      <Facts
                        items={[
                          ["Release", m.release],
                          ["Database version", String(m.schema_version)],
                          ["Kind", m.kind === "shared" ? "For all customers" : "For one customer"],
                          ...(m.kind === "dedicated"
                            ? ([["Includes", names(m.modules) || "The basics"]] as [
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
                      <Empty>No customer has a system of their own.</Empty>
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
                                Enter a release<span className="sr-only"> for {i.name}</span>
                              </Button>
                              <Button onClick={() => show({ name: "change", of: i })}>
                                Change<span className="sr-only"> {i.name}</span>
                              </Button>
                            </>
                          )
                        }
                      >
                        <Entry of={i} parts={names(i.modules) || "The basics"} />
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
                    finish(`${name} was added. Set it up as the written procedure says.`)
                  }
                />
              )}
              {open?.name === "change" && (
                <ChangeInstallation
                  of={open.of}
                  modules={modules}
                  onClose={close}
                  onDone={(name) => finish(`${name} was changed.`)}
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
          onDone={() => finish(`The release of ${open.of.name} was entered.`)}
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
            ["Customer", i.tenant_name],
            ["Release", latest?.release ?? "None yet"],
            ["Region", i.region],
            ["Upgrades", upgradeWords[i.upgrades]],
            ["Backups are kept", `${i.keep_backups_days} days`],
            ["Includes", parts],
          ]}
        />
        {i.note && <Prose>{i.note}</Prose>}
      </div>
      {i.releases.length > 0 && (
        <table className="table border-t border-border">
          <caption className="sr-only">Releases of {i.name}</caption>
          <thead>
            <tr>
              <th scope="col">Release</th>
              <th scope="col">Database version</th>
              <th scope="col">Installed</th>
              <th scope="col">Note</th>
            </tr>
          </thead>
          <tbody>
            {i.releases.map((r, n) => (
              <tr key={n}>
                <td className="font-semibold">{r.release}</td>
                <td data-label="Database version">{r.schema_version}</td>
                <td data-label="Installed">
                  {formatDay(r.installed_on)} by {r.by_name}
                </td>
                <td data-label="Note">{r.note ?? "None"}</td>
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
      <Input form={form} name="name" label="Name" />
      <Input
        form={form}
        name="web_address"
        label="Web address"
        hint="Such as https://community.example.com"
        inputMode="url"
      />
      <Input form={form} name="region" label="Region" hint="Where its data lies, such as Mumbai." />
      <Checks
        form={form}
        name="modules"
        label="Includes"
        options={modules.filter((m) => !m.always).map((m) => [m.code, m.name])}
      />
      <Select
        form={form}
        name="upgrades"
        label="It is upgraded"
        options={[
          ["each_release", upgradeWords.each_release],
          ["on_request", upgradeWords.on_request],
        ]}
      />
      <Input
        form={form}
        name="keep_backups_days"
        label="Days to keep backups"
        inputMode="numeric"
      />
      <TextArea
        form={form}
        name="note"
        label="Note"
        hint="Never write passwords or keys here."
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
      title="Add installation"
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
      save="Add installation"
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
            label="Customer"
            empty="Choose a customer"
            options={tenants.data.map((t) => [t.id, t.name])}
          />
          {tenants.hasNextPage && (
            <Button
              variant="quiet"
              busy={tenants.isFetchingNextPage}
              onClick={() => tenants.fetchNextPage()}
            >
              Show more customers
            </Button>
          )}
          <DetailFields form={form} modules={modules} />
        </>
      )}
    </FormDialog>
  );
}
const addForm = z.object({ tenant_id: chosen("Choose a customer."), ...fields });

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
      title={`Change ${i.name}`}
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
      save="Save changes"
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
            label="State"
            options={Object.entries(states) as [string, string][]}
          />
          <DetailFields form={form} modules={modules} />
          <p className="text-sm text-muted-foreground">
            This changes our record only. What runs there is changed on its own server.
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
    message: "Make a backup and try it before you upgrade.",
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
      title={`Release of ${i.name}`}
      schema={releaseForm}
      defaults={{
        release: "",
        schema_version: "",
        installed_on: today(),
        backup_checked: [],
        note: "",
      }}
      save="Enter release"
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
          <p>Copy what the health check on that server shows after the upgrade.</p>
          <Input form={form} name="release" label="Release" />
          <Input form={form} name="schema_version" label="Database version" inputMode="numeric" />
          <Input form={form} name="installed_on" label="Installed on" type="date" />
          <Checks
            form={form}
            name="backup_checked"
            label="Backup"
            options={[["yes", "A backup was made before, and it was tried"]]}
          />
          <TextArea form={form} name="note" label="Note" rows={3} />
        </>
      )}
    </FormDialog>
  );
}
