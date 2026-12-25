"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { PageHeader } from "@/components/ui";
import { navigation } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";

/** Opens the first screen of the person's role. Some roles have none yet. */
export function Home() {
  const router = useRouter();
  const { me } = useCurrent();
  const first = navigation(me)[0]?.href;

  useEffect(() => {
    if (first) router.replace(first);
  }, [first, router]);

  if (first) return null;
  return (
    <PageHeader
      title={`Hello, ${me.user.display_name}`}
      intro={
        me.mfa.needed
          ? undefined
          : `You are signed in to ${me.context.society_name || me.context.tenant_name}. This version has no screens for your role; you can manage your password and devices under “Your sign-in”.`
      }
    />
  );
}
