import { Card } from "~/shared/ui/Card";
import CardHeader from "~/shared/ui/CardHeader";
import { Skeleton } from "~/shared/ui/Skeleton";

export function InterestGraphSkeleton() {
  return (
    <div className="flex flex-col items-start w-full max-w-[550px]">
      <CardHeader isOffset>Interest over time</CardHeader>
      <Card className="flex flex-col items-center w-full h-[150px] sm:h-[175px] text-[12px] p-6">
        <div className="w-full h-[120px] relative overflow-hidden rounded-base flex justify-around items-center">
          <Skeleton tone="base" className="w-full h-3/4" />
        </div>
      </Card>
    </div>
  );
}
