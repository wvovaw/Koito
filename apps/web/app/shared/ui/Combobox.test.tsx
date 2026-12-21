import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { Combobox } from "./Combobox";

interface Item {
  id: number;
  name: string;
}

const items: Item[] = [
  { id: 1, name: "Alpha" },
  { id: 2, name: "Beta" },
];

const itemToString = (item: Item | null) => item?.name ?? "";

describe("Combobox", () => {
  it("renders an accessible input, opens the listbox and selects an item by click", async () => {
    const onInputValueChange = vi.fn();
    const onSelectedItemChange = vi.fn();
    const user = userEvent.setup();

    render(
      <Combobox
        items={items}
        itemToString={itemToString}
        itemKey={(item) => item.id}
        onInputValueChange={onInputValueChange}
        onSelectedItemChange={onSelectedItemChange}
        ariaLabel="Pick an item"
        itemClassName="item"
      />,
    );

    const input = screen.getByRole("combobox", { name: "Pick an item" });
    expect(input).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("option")).not.toBeInTheDocument();

    await user.type(input, "Al");

    const option = await screen.findByRole("option", { name: "Alpha" });
    expect(option).toHaveClass("item");
    expect(screen.getByRole("listbox")).toBeInTheDocument();
    expect(input).toHaveAttribute("aria-expanded", "true");
    expect(onInputValueChange).toHaveBeenCalledWith("Al");

    await user.click(option);

    expect(onSelectedItemChange).toHaveBeenCalledWith(items[0]);
    expect(input).toHaveValue("Alpha");
  });

  it("supports keyboard navigation and closing with Escape", async () => {
    const onSelectedItemChange = vi.fn();
    const user = userEvent.setup();

    render(
      <Combobox
        items={items}
        itemToString={itemToString}
        onSelectedItemChange={onSelectedItemChange}
        ariaLabel="Keyboard picker"
      />,
    );

    const input = screen.getByRole("combobox", { name: "Keyboard picker" });
    await user.type(input, "a");
    expect(await screen.findByRole("option", { name: "Alpha" })).toBeInTheDocument();

    await user.keyboard("{ArrowDown}{Enter}");
    expect(onSelectedItemChange).toHaveBeenCalledWith(items[0]);

    await user.click(input);
    expect(await screen.findByRole("option", { name: "Alpha" })).toBeInTheDocument();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("option")).not.toBeInTheDocument());
  });

  it("supports controlled input values and custom menu rendering", async () => {
    const onInputValueChange = vi.fn();
    const onSelectedItemChange = vi.fn();
    const user = userEvent.setup();

    const { rerender } = render(
      <Combobox
        items={["one", "two"]}
        inputValue="on"
        onInputValueChange={onInputValueChange}
        onSelectedItemChange={onSelectedItemChange}
        ariaLabel="Controlled combobox"
      >
        {({ isOpen, items: menuItems, getMenuProps, getItemProps }) => (
          <ul {...getMenuProps()} data-testid="custom-menu">
            {isOpen &&
              menuItems.map((item, index) => (
                <li key={item} {...getItemProps({ item, index })}>
                  {`Custom ${item}`}
                </li>
              ))}
          </ul>
        )}
      </Combobox>,
    );

    const input = screen.getByRole("combobox", { name: "Controlled combobox" });
    expect(input).toHaveValue("on");

    await user.type(input, "e");
    expect(onInputValueChange).toHaveBeenCalledWith("one");

    rerender(
      <Combobox
        items={["one", "two"]}
        inputValue="two"
        onInputValueChange={onInputValueChange}
        onSelectedItemChange={onSelectedItemChange}
        ariaLabel="Controlled combobox"
      >
        {({ isOpen, items: menuItems, getMenuProps, getItemProps }) => (
          <ul {...getMenuProps()} data-testid="custom-menu">
            {isOpen &&
              menuItems.map((item, index) => (
                <li key={item} {...getItemProps({ item, index })}>
                  {`Custom ${item}`}
                </li>
              ))}
          </ul>
        )}
      </Combobox>,
    );
    expect(screen.getByRole("combobox", { name: "Controlled combobox" })).toHaveValue("two");

    await user.click(await screen.findByRole("option", { name: "Custom two" }));
    expect(onSelectedItemChange).toHaveBeenCalledWith("two");
  });

  it("uses primitive items by default, forwards input classes, and handles absent callbacks", async () => {
    const user = userEvent.setup();

    render(
      <Combobox
        items={["Alpha", "Beta"]}
        ariaLabel="Primitive picker"
        placeholder="Search items"
        autoFocus
        className="wrapper"
        inputClassName="input"
        menuClassName="menu"
      />,
    );

    const input = screen.getByRole("combobox", { name: "Primitive picker" });
    expect(input).toHaveAttribute("placeholder", "Search items");
    expect(input).toHaveFocus();
    expect(input).toHaveClass("input");
    expect(input.closest(".wrapper")).not.toBeNull();
    expect(screen.getByRole("listbox")).toHaveClass("menu", "hidden");

    await user.type(input, "Al");
    const option = await screen.findByRole("option", { name: "Alpha" });
    expect(screen.getByRole("listbox")).not.toHaveClass("hidden");

    await user.click(option);
    expect(input).toHaveValue("Alpha");

    await user.clear(input);
    expect(input).toHaveValue("");
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.getByRole("listbox")).toHaveClass("hidden"));
  });
});
