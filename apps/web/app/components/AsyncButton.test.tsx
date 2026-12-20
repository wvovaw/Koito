import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Trash } from "lucide-react";
import { describe, expect, it, vi } from "vitest";

import { AsyncButton } from "./AsyncButton";

describe("AsyncButton", () => {
  it("gives icon-only buttons an accessible name and uses type=button", async () => {
    const onClick = vi.fn();
    const user = userEvent.setup();

    render(
      <AsyncButton onClick={onClick} ariaLabel="Delete alias">
        <Trash size={16} />
      </AsyncButton>,
    );

    const button = screen.getByRole("button", { name: "Delete alias" });
    expect(button).toHaveAttribute("type", "button");

    await user.click(button);

    expect(onClick).toHaveBeenCalledTimes(1);
  });

  it("keeps visible text as the accessible name without ariaLabel", () => {
    render(<AsyncButton onClick={vi.fn()}>Submit</AsyncButton>);

    expect(screen.getByRole("button", { name: "Submit" })).toBeInTheDocument();
  });
});
