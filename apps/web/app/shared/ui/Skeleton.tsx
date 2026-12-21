import type { ComponentPropsWithoutRef } from "react";

interface SkeletonProps extends ComponentPropsWithoutRef<"div"> {
  tone?: "secondary" | "base";
}

export function Skeleton({ tone = "secondary", className = "", ...props }: SkeletonProps) {
  const toneClass = tone === "base" ? "bg" : "bg-secondary";
  return (
    <div
      aria-hidden="true"
      className={`${toneClass} animate-pulse rounded-(--border-radius) ${className}`.trim()}
      {...props}
    />
  );
}
