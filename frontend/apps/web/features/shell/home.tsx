"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { Empty, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { useApprovals } from "@/features/governance/approvals";
import { NoticeList, useNotices } from "@/features/governance/notices";
import { floorName, uses } from "@/features/property/words";
import { api, call } from "@/lib/api/client";
import { decides, navigation, onlyResident } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";

/** In a society: what is new and what waits. Elsewhere: the first screen of the person's role. */
export function Home() {
  const router = useRouter();
  const { me, can } = useCurrent();
  const links = navigation(me).filter((item) => item.href !== "/");
  const first = me.context.kind === "society" ? undefined : links[0]?.href;

  useEffect(() => {
    if (first) router.replace(first);
  }, [first, router]);

  if (first) return null;
  const place = me.context.society_name || me.context.tenant_name;
  return (
    <>
      <PageHeader
        title={`Hello, ${me.user.display_name}`}
        intro={
          links.length || me.mfa.needed
            ? `You are signed in to ${place}.`
            : `You are signed in to ${place}. This version has no screens for your role; you can manage your password and devices under “Your sign-in”.`
        }
      />
      <div className="space-y-10">
        {decides(can) && <Waiting />}
        {can("property.unit.view") && onlyResident(me) && <MyUnits />}
        {can("society.notice.view") && <LatestNotices />}
      </div>
    </>
  );
}

function Waiting() {
  const approvals = useApprovals();
  const count = approvals.data?.filter((approval) => approval.can_decide).length ?? 0;
  if (count === 0) return null;
  const more = approvals.hasNextPage ? "More than " : "";
  return (
    <p className="rounded-md border-l-4 border-marigold bg-marigold-soft px-4 py-3">
      <Link href="/approvals" className="link">
        {more}
        {count === 1 ? "1 decision waits" : `${count} decisions wait`} for you
      </Link>
    </p>
  );
}

function LatestNotices() {
  const notices = useNotices();
  return (
    <Section
      title="Notices"
      action={
        <Link href="/notices" className="link">
          All notices
        </Link>
      }
    >
      <Loaded query={notices}>
        {(rows) => {
          const latest = rows.filter((notice) => notice.status === "published").slice(0, 5);
          return (
            <Panel>
              {latest.length === 0 ? (
                <Empty>There are no notices at the moment.</Empty>
              ) : (
                <NoticeList rows={latest} />
              )}
            </Panel>
          );
        }}
      </Loaded>
    </Section>
  );
}

function MyUnits() {
  const { societyId } = useCurrent();
  const units = usePages(["units", societyId, "", ""], (cursor) =>
    call(
      api.GET("/societies/{societyId}/units", {
        params: { path: { societyId }, query: { cursor } },
      }),
    ),
  );
  return (
    <Section title="Your units">
      <Loaded query={units}>
        {(rows) => (
          <ul className="grid gap-3 sm:grid-cols-2">
            {rows.map((unit) => (
              <li key={unit.id}>
                <Panel className="px-4 py-3">
                  <Link href={`/units/${unit.id}`} className="link text-xl">
                    {unit.code}
                  </Link>
                  <p className="text-muted">
                    {[unit.building_name, floorName(unit), uses[unit.occupancy]]
                      .filter(Boolean)
                      .join(", ")}
                  </p>
                </Panel>
              </li>
            ))}
          </ul>
        )}
      </Loaded>
    </Section>
  );
}
