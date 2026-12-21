import { render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import LazyInterestGraph from "./LazyInterestGraph";

vi.mock("./InterestGraph", () => {
  throw new Error("Failed to load interest graph chunk");
});

describe("LazyInterestGraph load failure", () => {
  it("shows an inline error for the card variant and nothing for the background variant", async () => {
    render(
      <>
        <div data-testid="card">
          <LazyInterestGraph type="artist" id={7} />
        </div>
        <div data-testid="background">
          <LazyInterestGraph type="artist" id={7} variant="background" />
        </div>
      </>,
    );

    expect(await screen.findByText("Error: Failed to load interest graph")).toBeInTheDocument();
    await waitFor(() => {
      expect(document.querySelector(".animate-pulse")).not.toBeInTheDocument();
    });
    expect(screen.getByTestId("background")).toBeEmptyDOMElement();
  });
});
