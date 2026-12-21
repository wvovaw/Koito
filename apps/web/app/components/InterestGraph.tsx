import { useQuery } from "@tanstack/react-query";
import { Area, AreaChart } from "recharts";

import { apiClient, unwrap, type InterestBucket } from "~/shared/api/client";
import { useTheme } from "~/shared/hooks/useTheme";
import { Card } from "~/shared/ui/Card";
import CardHeader from "~/shared/ui/CardHeader";
import { Skeleton } from "~/shared/ui/Skeleton";

interface Props {
  buckets?: number;
  type: string;
  id: number;
  variant?: "card" | "background";
}

async function getInterest(args: { buckets: number; type: string; id: number }): Promise<InterestBucket[]> {
  const { buckets, id } = args;
  switch (args.type.toLowerCase()) {
    case "artist":
      return unwrap(
        await apiClient.GET("/apis/web/v1/artist/{id}/interest", {
          params: { path: { id }, query: { buckets } },
        }),
      );
    case "album":
      return unwrap(
        await apiClient.GET("/apis/web/v1/album/{id}/interest", {
          params: { path: { id }, query: { buckets } },
        }),
      );
    case "track":
      return unwrap(
        await apiClient.GET("/apis/web/v1/track/{id}/interest", {
          params: { path: { id }, query: { buckets } },
        }),
      );
    default:
      throw new Error(`Unsupported interest type: ${args.type}`);
  }
}

export default function InterestGraph({ buckets = 16, type, id, variant = "card" }: Props) {
  const args = {
    buckets,
    type: type,
    id: id,
  };
  const { isPending, isError, data, error } = useQuery({
    queryKey: ["interest", args],
    queryFn: () => getInterest(args),
  });

  const { theme } = useTheme();
  const color = theme.primary;

  const title = "Interest over time";
  const isBackground = variant === "background";

  if (isPending) {
    return isBackground ? null : <InterestGraphSkeleton />;
  } else if (isError) {
    return isBackground ? null : (
      <div className="w-full max-w-[550px]">
        <CardHeader isOffset>{title}</CardHeader>
        <p className="error">Error: {error.message}</p>
      </div>
    );
  }

  // Note: I would really like to have the animation for the graph, however
  // the line graph can get weirdly clipped before the animation is done
  // so I think I just have to remove it for now.

  const chart = (
    <AreaChart
      style={{
        width: "100%",
        overflow: "visible",
        height: isBackground ? "100%" : "120px",
      }}
      data={data}
      margin={isBackground ? { top: 60, bottom: 0 } : { top: 20, bottom: 15 }}
    >
      <defs>
        <linearGradient id="colorGradient" x1="0" y1="0" x2="0" y2="1">
          <stop offset="5%" stopColor={color} stopOpacity={0.5} />
          <stop offset="95%" stopColor={color} stopOpacity={0} />
        </linearGradient>
      </defs>
      <Area
        dataKey="listen_count"
        type={isBackground ? "monotone" : "natural"}
        stroke="none"
        fill="url(#colorGradient)"
        animationDuration={0}
        animationEasing="ease-in-out"
        activeDot={false}
      />
      <Area
        dataKey="listen_count"
        type={isBackground ? "monotone" : "natural"}
        stroke={color}
        fill="none"
        strokeWidth={isBackground ? 1.5 : 2}
        animationDuration={0}
        animationEasing="ease-in-out"
        dot={false}
        activeDot={false}
        style={{ filter: `drop-shadow(0px 0px 0px ${color})` }}
      />
    </AreaChart>
  );

  if (isBackground) {
    return (
      <div className="pointer-events-none w-full h-full" aria-hidden="true">
        {chart}
      </div>
    );
  }

  return (
    <div className="flex flex-col items-start w-full max-w-[550px]">
      <CardHeader isOffset>{title}</CardHeader>
      <Card className="flex flex-col items-center w-full h-[150px] sm:h-[175px] text-[12px] p-6">{chart}</Card>
    </div>
  );
}

export function InterestGraphSkeleton() {
  return (
    <div className="flex flex-col items-start w-full max-w-[550px]">
      <CardHeader isOffset>Interest over time</CardHeader>
      <Card className="flex flex-col items-center w-full h-[150px] sm:h-[175px] text-[12px] p-6">
        <div className="w-full h-[120px] relative overflow-hidden rounded-(--border-radius) flex justify-around items-center">
          <Skeleton tone="base" className="w-full h-3/4" />
        </div>
      </Card>
    </div>
  );
}
