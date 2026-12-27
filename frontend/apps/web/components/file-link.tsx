"use client";

import type { ReactNode } from "react";

import { app } from "@/lib/app";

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
      {children}: open CommunityOS in a browser for this file.
    </p>
  ) : (
    <a href={href} download className={className}>
      {children}
    </a>
  );
