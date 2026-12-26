"use client";

import { useEffect, useRef } from "react";

const cell = { width: 46, height: 58 };
const pane = { width: 24, height: 34 };
const reach = 150; // How far from the pointer lights go on.

/** The same house on every visit: which windows are lit depends only on where they are. */
const chance = (column: number, row: number) => {
  const x = Math.sin(column * 127.1 + row * 311.7) * 43758.5453;
  return x - Math.floor(x);
};

/**
 * The front of a housing block in the evening. Windows light up near the pointer, and now and then by
 * themselves. After “Dot Grid” of React Bits. For those who prefer less motion it stands still.
 */
export function Facade({ className }: { className?: string }) {
  const ref = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const canvas = ref.current!;
    const brush = canvas.getContext("2d");
    if (!brush) return;
    const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
    const pointer = { x: -1e4, y: -1e4 };
    let windows: { x: number; y: number; own: boolean; light: number }[] = [];
    let frame = 0;

    const draw = () => {
      brush.clearRect(0, 0, canvas.width, canvas.height);
      let moving = false;
      for (const w of windows) {
        const distance = Math.hypot(
          w.x + pane.width / 2 - pointer.x,
          w.y + pane.height / 2 - pointer.y,
        );
        const goal = Math.max(w.own ? 0.85 : 0, 1 - distance / reach);
        const next = still ? goal : w.light + (goal - w.light) * (goal > w.light ? 0.16 : 0.035);
        moving ||= Math.abs(next - goal) > 0.01;
        w.light = Math.abs(next - goal) > 0.01 ? next : goal;
        brush.fillStyle = "rgb(255 255 255 / 0.09)";
        brush.fillRect(w.x, w.y, pane.width, pane.height);
        if (w.light > 0.02) {
          brush.fillStyle = `rgb(242 176 30 / ${w.light * 0.9})`;
          brush.fillRect(w.x, w.y, pane.width, pane.height);
        }
        // The bars of the window, and the sill below it.
        brush.fillStyle = "rgb(12 38 84 / 0.55)";
        brush.fillRect(w.x + pane.width / 2 - 1, w.y, 2, pane.height);
        brush.fillRect(w.x, w.y + pane.height * 0.36, pane.width, 2);
        brush.fillStyle = "rgb(255 255 255 / 0.2)";
        brush.fillRect(w.x - 3, w.y + pane.height + 2, pane.width + 6, 2);
      }
      frame = moving ? requestAnimationFrame(draw) : 0;
    };
    const wake = () => {
      if (!frame) frame = requestAnimationFrame(draw);
    };
    const build = () => {
      const { width, height } = canvas.getBoundingClientRect();
      const scale = Math.min(devicePixelRatio, 2);
      canvas.width = width * scale;
      canvas.height = height * scale;
      brush.setTransform(scale, 0, 0, scale, 0, 0);
      const columns = Math.floor(width / cell.width);
      const left = (width - columns * cell.width + cell.width - pane.width) / 2;
      windows = Array.from({ length: columns * Math.ceil(height / cell.height) }, (_, i) => {
        const [column, row] = [i % columns, Math.floor(i / columns)];
        const own = chance(column, row) < 0.17;
        return {
          x: left + column * cell.width,
          y: 14 + row * cell.height,
          own,
          light: own ? 0.85 : 0,
        };
      });
      wake();
    };
    const move = (event: PointerEvent) => {
      const box = canvas.getBoundingClientRect();
      pointer.x = event.clientX - box.left;
      pointer.y = event.clientY - box.top;
      wake();
    };

    const size = new ResizeObserver(build);
    size.observe(canvas);
    if (still) return () => size.disconnect();
    window.addEventListener("pointermove", move);
    const evening = setInterval(() => {
      const one = windows[Math.floor(Math.random() * windows.length)];
      if (!one || document.hidden) return;
      one.own = !one.own;
      wake();
    }, 1800);
    return () => {
      size.disconnect();
      window.removeEventListener("pointermove", move);
      clearInterval(evening);
      cancelAnimationFrame(frame);
    };
  }, []);
  return <canvas ref={ref} aria-hidden className={className} />;
}
