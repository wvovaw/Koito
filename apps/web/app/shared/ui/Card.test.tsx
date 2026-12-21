import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { Card } from "./Card";

describe("Card", () => {
  it("renders children with the shared card class and custom classes", () => {
    render(
      <Card className="p-4" data-testid="card">
        Card content
      </Card>,
    );

    const card = screen.getByTestId("card");
    expect(card).toHaveTextContent("Card content");
    expect(card).toHaveClass("card", "p-4");
  });
});
