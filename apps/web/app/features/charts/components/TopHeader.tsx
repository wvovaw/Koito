import PeriodSelector from "~/components/PeriodSelector";
import CardHeader from "~/shared/ui/CardHeader";

interface PeriodProps {
  period: string;
  onPeriodChange?: (period: string) => void;
}

export function topPeriodPicker(period: string, onPeriodChange?: (period: string) => void) {
  return onPeriodChange ? <PeriodSelector compact current={period} setter={onPeriodChange} disableCache /> : undefined;
}

export function TopHeader({
  title,
  period,
  onPeriodChange,
  to,
}: PeriodProps & {
  title: string;
  to?: string;
}) {
  return (
    <CardHeader to={to} isOffset right={topPeriodPicker(period, onPeriodChange)}>
      {title}
    </CardHeader>
  );
}
