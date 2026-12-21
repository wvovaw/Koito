import { average } from "color.js";

export type Rgb = [number, number, number];

export async function averageColor(src: string, amount = 1): Promise<Rgb> {
  return (await average(src, { amount })) as Rgb;
}

export function toRgba([r, g, b]: Rgb, alpha = 0.2): string {
  return `rgba(${r},${g},${b},${alpha})`;
}
