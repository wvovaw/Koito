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
  return (
    <div className="w-full">
      <CardHeader isOffset right={right}>
        {header}
      </CardHeader>
      <Card className="w-full animate-pulse">
        <div
          className="relative bg w-full aspect-square"
          style={{
            borderRadius: "var(--border-radius) var(--border-radius) 0 0",
            maskImage: "linear-gradient(to bottom, black, transparent)",
            WebkitMaskImage: "linear-gradient(to bottom, black, transparent)",
          }}
        >
          <div className="absolute bottom-10 left-5 flex flex-col gap-2">
            <div className="h-7 w-48 bg animate-pulse rounded-(--border-radius)" />
            <div className="h-4 w-32 bg animate-pulse rounded-(--border-radius)" />
            <div className="h-3 w-16 bg animate-pulse rounded-(--border-radius)" />
          </div>
        </div>
        <div className="flex flex-col items-start">
          {Array.from({ length: numItems - 1 }).map((_, i) => (
            <div className="px-6 pb-6" key={i}>
              <MediaItemSkeleton bgColor="bg" size="md" subtitle meta />
            </div>
          ))}
        </div>
      </Card>
    </div>
  );
}
