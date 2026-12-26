"use client";

import { useEffect, useRef, useState } from "react";

/**
 * A figure that runs to its new value, so that a change is noticed. After “Count Up” of React Bits, but the
 * first value stands at once: nobody should wait for a number, and those who prefer less motion never do.
 */
export function CountUp({ value, format }: { value: number; format: (value: number) => string }) {
  const [shown, setShown] = useState(value);
  const from = useRef(value);
  useEffect(() => {
    const start = from.current;
    if (start === value) return;
    let frame = 0;
    const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
    const began = performance.now();
    const step = (now: number) => {
      const t = still ? 1 : Math.min(1, (now - began) / 600);
      from.current = t === 1 ? value : Math.round(start + (value - start) * (1 - (1 - t) ** 3));
      setShown(from.current);
      if (t < 1) frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  }, [value]);
  if (shown === value) return format(value);
  return (
    <>
      <span aria-hidden>{format(shown)}</span>
      <span className="sr-only">{format(value)}</span>
    </>
  );
}
