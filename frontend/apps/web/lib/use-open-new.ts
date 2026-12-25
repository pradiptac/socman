"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";

/** Opens the page of a record that was just added. Lists read earlier do not have it yet. */
export function useOpenNew() {
  const client = useQueryClient();
  const router = useRouter();
  return (path: string) => {
    void client.invalidateQueries();
    router.push(path);
  };
}
