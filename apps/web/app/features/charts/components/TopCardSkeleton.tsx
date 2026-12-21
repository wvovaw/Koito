import type { ReactNode } from "react";

import { Card } from "~/shared/ui/Card";
import CardHeader from "~/shared/ui/CardHeader";
import { MediaItemSkeleton } from "~/shared/ui/MediaItem";

interface TopCardSkeletonProps {
  header: string;
  numItems?: number;
  right?: ReactNode;
}

export function TopCardSkeleton({ header, numItems = 5, right }: TopCardSkeletonProps) {
  const skeletonRows = Array.from({ length: numItems - 1 }, (_, index) => `top-card-skeleton-row-${index + 1}`);
  return (
    <div className="w-full">
      <CardHeader isOffset right={right}>
        {header}
      </CardHeader>
      <Card className="w-full animate-pulse">
        <div
          className="relative bg-bg w-full aspect-square"
          style={{
            borderRadius: "var(--border-radius) var(--border-radius) 0 0",
            maskImage: "linear-gradient(to bottom, black, transparent)",
            WebkitMaskImage: "linear-gradient(to bottom, black, transparent)",
          }}
        >
          <div className="absolute bottom-10 left-5 flex flex-col gap-2">
            <div className="h-7 w-48 bg-bg animate-pulse rounded-base" />
            <div className="h-4 w-32 bg-bg animate-pulse rounded-base" />
            <div className="h-3 w-16 bg-bg animate-pulse rounded-base" />
          </div>
        </div>
        <div className="flex flex-col items-start">
          {skeletonRows.map((rowKey) => (
            <div className="px-6 pb-6" key={rowKey}>
              <MediaItemSkeleton tone="base" size="md" subtitle meta />
            </div>
          ))}
        </div>
      </Card>
    </div>
  );
}
