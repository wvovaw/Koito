import { Component, lazy, Suspense, type ReactNode } from "react";

import type { WorldMapProps } from "./WorldMap";

import { WorldMapSkeleton } from "./WorldMapSkeleton";

const WorldMap = lazy(() => import("./WorldMap"));

interface BoundaryProps {
  fallback: ReactNode;
  children: ReactNode;
}

interface BoundaryState {
  failed: boolean;
}

class WorldMapErrorBoundary extends Component<BoundaryProps, BoundaryState> {
  state: BoundaryState = { failed: false };

  static getDerivedStateFromError(): BoundaryState {
    return { failed: true };
  }

  render() {
    return this.state.failed ? this.props.fallback : this.props.children;
  }
}

export default function LazyWorldMap(props: WorldMapProps) {
  return (
    <WorldMapErrorBoundary fallback={<p className="text-error">Error: Failed to load world map</p>}>
      <Suspense fallback={<WorldMapSkeleton />}>
        <WorldMap {...props} />
      </Suspense>
    </WorldMapErrorBoundary>
  );
}
