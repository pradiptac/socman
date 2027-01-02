"use client";

import type { ReactNode } from "react";

import { app } from "@/lib/app";
import { tx } from "@/lib/language";

/** A file that our own server makes for a signed-in person. The app from a store cannot fetch it. */
export const FileLink = ({
  href,
  className = "link",
  children,
}: {
  href: string;
  className?: string;
  children: ReactNode;
}) =>
  app() ? (
    <p className="text-sm text-muted-foreground">
      {tx("{children}: open CommunityOS in a browser for this file.", { children })}
    </p>
  ) : (
    <a href={href} download className={className}>
      {children}
    </a>
  );
