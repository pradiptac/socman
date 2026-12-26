/**
 * What a meter shows, in thousandths. Worked out on the digits so that nothing is rounded. Commas are for
 * thousands only: "12,1" may mean 12.1, so it is refused.
 */
export function readMilli(typed: string): number | undefined {
  if (typed.includes(",") && !/^\s*\d{1,3}(,\d{2,3})*,\d{3}(\.\d+)?\s*$/.test(typed))
    return undefined;
  const [, whole, part = ""] =
    typed.replace(/[\s,]/g, "").match(/^(\d{1,9})(?:\.(\d{1,3}))?$/) ?? [];
  return whole ? Number(whole + part.padEnd(3, "0")) : undefined;
}

/** 1204500 becomes "1204.5", as it stands on the meter. */
export function showMilli(milli: number): string {
  const whole = Math.floor(milli / 1000);
  const part = String(milli % 1000)
    .padStart(3, "0")
    .replace(/0+$/, "");
  return part ? `${whole}.${part}` : String(whole);
}
