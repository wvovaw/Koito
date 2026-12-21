import { Button } from "./Button";

interface PaginationProps {
  page: number;
  hasNextPage: boolean;
  onPrev: () => void;
  onNext: () => void;
  className?: string;
}

export function Pagination({ page, hasNextPage, onPrev, onNext, className = "" }: PaginationProps) {
  return (
    <nav aria-label="Pagination" className={`flex gap-15 mx-auto ${className}`.trim()}>
      <Button variant="default" onClick={onPrev} disabled={page <= 1}>
        Prev
      </Button>
      <Button variant="default" onClick={onNext} disabled={!hasNextPage}>
        Next
      </Button>
    </nav>
  );
}
