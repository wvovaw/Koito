import { Component, lazy, Suspense, type ReactNode } from "react";

import CardHeader from "~/shared/ui/CardHeader";

import type { InterestGraphProps } from "./InterestGraph";

import { InterestGraphSkeleton } from "./InterestGraphSkeleton";

const InterestGraph = lazy(() => import("./InterestGraph"));

interface BoundaryProps {
  fallback: ReactNode;
  children: ReactNode;
}

interface BoundaryState {
  failed: boolean;
}

class InterestGraphErrorBoundary extends Component<BoundaryProps, BoundaryState> {
  state: BoundaryState = { failed: false };

  static getDerivedStateFromError(): BoundaryState {
    return { failed: true };
  }

  render() {
    return this.state.failed ? this.props.fallback : this.props.children;
  }
}

export default function LazyInterestGraph(props: InterestGraphProps) {
  const isBackground = props.variant === "background";
  const loadingFallback = isBackground ? null : <InterestGraphSkeleton />;
  const errorFallback = isBackground ? null : (
    <div className="w-full max-w-[550px]">
      <CardHeader isOffset>Interest over time</CardHeader>
      <p className="text-error">Error: Failed to load interest graph</p>
    </div>
  );

  return (
    <InterestGraphErrorBoundary fallback={errorFallback}>
      <Suspense fallback={loadingFallback}>
        <InterestGraph {...props} />
      </Suspense>
    </InterestGraphErrorBoundary>
  );
}
