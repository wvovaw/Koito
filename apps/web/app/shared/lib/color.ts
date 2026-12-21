import { average } from "color.js";

export type Rgb = [number, number, number];

export async function averageColor(src: string, amount = 1): Promise<Rgb> {
  return (await average(src, { amount })) as Rgb;
}

export function toRgba([r, g, b]: Rgb, alpha = 0.2): string {
  return `rgba(${r},${g},${b},${alpha})`;
}

// Eased with https://larsenwork.com/easing-gradients/
export const easedFadeGradient = `linear-gradient(to top,
            var(--color-bg-secondary) 0%,
            color-mix(in srgb, var(--color-bg-secondary) 99%, transparent) 5%,
            color-mix(in srgb, var(--color-bg-secondary) 95%, transparent) 12%,
            color-mix(in srgb, var(--color-bg-secondary) 86%, transparent) 20%,
            color-mix(in srgb, var(--color-bg-secondary) 72%, transparent) 28%,
            color-mix(in srgb, var(--color-bg-secondary) 55%, transparent) 36%,
            color-mix(in srgb, var(--color-bg-secondary) 37%, transparent) 44%,
            color-mix(in srgb, var(--color-bg-secondary) 22%, transparent) 51%,
            color-mix(in srgb, var(--color-bg-secondary) 11%, transparent) 57%,
            color-mix(in srgb, var(--color-bg-secondary) 4%, transparent) 61%,
            color-mix(in srgb, var(--color-bg-secondary) 1%, transparent) 63.5%,
            transparent 65%)`;
