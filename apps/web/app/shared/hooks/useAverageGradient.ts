import { useEffect, useState } from "react";

import { averageColor, toRgba } from "~/shared/lib/color";
import { themeVars } from "~/shared/styles/vars.css";

export interface AverageGradientOptions {
  amount?: number;
  alpha?: number;
  fallback?: string;
}

interface GradientResult {
  src: string;
  amount: number;
  alpha: number;
  color: string;
}

export default function useAverageGradient(imageSrc: string | undefined, options: AverageGradientOptions = {}): string {
  const { amount = 1, alpha = 0.2, fallback = `var(${themeVars.bg})` } = options;
  const [result, setResult] = useState<GradientResult>();

  useEffect(() => {
    if (!imageSrc) return;
    let cancelled = false;
    averageColor(imageSrc, amount)
      .then((rgb) => {
        if (!cancelled) {
          setResult({ src: imageSrc, amount, alpha, color: toRgba(rgb, alpha) });
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [imageSrc, amount, alpha]);

  if (!imageSrc || result?.src !== imageSrc || result.amount !== amount || result.alpha !== alpha) {
    return fallback;
  }
  return result.color;
}
