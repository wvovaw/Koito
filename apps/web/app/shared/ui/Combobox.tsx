import type { ReactNode } from "react";

import { useCombobox, type UseComboboxGetItemProps, type UseComboboxGetMenuProps } from "downshift";

export interface ComboboxRenderState<T> {
  isOpen: boolean;
  items: T[];
  selectedItem: T | null;
  highlightedIndex: number;
  inputValue: string;
  getMenuProps: UseComboboxGetMenuProps;
  getItemProps: UseComboboxGetItemProps<T>;
}

export interface ComboboxProps<T> {
  items: T[];
  itemToString?: (item: T | null) => string;
  itemKey?: (item: T) => string | number;
  onInputValueChange?: (inputValue: string) => void;
  onSelectedItemChange?: (selectedItem: T | null) => void;
  inputValue?: string;
  ariaLabel: string;
  placeholder?: string;
  autoFocus?: boolean;
  className?: string;
  inputClassName?: string;
  menuClassName?: string;
  itemClassName?: string;
  children?: (state: ComboboxRenderState<T>) => ReactNode;
}

function defaultItemToString<T>(item: T | null): string {
  return item == null ? "" : String(item);
}

export function Combobox<T>({
  items,
  itemToString,
  itemKey,
  onInputValueChange,
  onSelectedItemChange,
  inputValue,
  ariaLabel,
  placeholder,
  autoFocus,
  className,
  inputClassName,
  menuClassName,
  itemClassName,
  children,
}: ComboboxProps<T>) {
  const stringifyItem = itemToString ?? defaultItemToString;
  const getItemKey = itemKey ?? stringifyItem;
  const combobox = useCombobox<T>({
    items,
    itemToString: stringifyItem,
    ...(inputValue !== undefined ? { inputValue } : {}),
    onInputValueChange: ({ inputValue: nextInputValue }) => onInputValueChange?.(nextInputValue),
    onSelectedItemChange: ({ selectedItem: nextSelectedItem }) => onSelectedItemChange?.(nextSelectedItem ?? null),
  });

  const {
    isOpen,
    highlightedIndex,
    selectedItem,
    getMenuProps,
    getItemProps,
    getInputProps,
    inputValue: currentInputValue,
  } = combobox;

  return (
    <div className={className}>
      <input
        {...getInputProps({
          "aria-label": ariaLabel,
          placeholder,
          autoFocus,
        })}
        className={inputClassName}
      />
      {children ? (
        children({
          isOpen,
          items,
          selectedItem,
          highlightedIndex,
          inputValue: currentInputValue,
          getMenuProps,
          getItemProps,
        })
      ) : (
        <ul
          {...getMenuProps()}
          className={`${menuClassName ?? ""} ${isOpen && items.length > 0 ? "" : "hidden"}`.trim()}
        >
          {isOpen &&
            items.map((item, index) => (
              <li key={getItemKey(item)} {...getItemProps({ item, index })} className={itemClassName}>
                {stringifyItem(item)}
              </li>
            ))}
        </ul>
      )}
    </div>
  );
}
