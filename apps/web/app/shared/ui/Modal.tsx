import { useEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";

const FOCUSABLE_SELECTOR =
  'button:not(:disabled), [href], input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])';

interface ModalProps {
  isOpen: boolean;
  onClose: () => void;
  children: ReactNode;
  maxW?: number;
  h?: number;
  ariaLabel?: string;
  align?: "center" | "top";
}

function getFocusableElements(container: HTMLElement): HTMLElement[] {
  return Array.from(container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR));
}

export function Modal({ isOpen, onClose, children, maxW, h, ariaLabel, align = "center" }: ModalProps) {
  const modalRef = useRef<HTMLDivElement>(null);
  const [shouldRender, setShouldRender] = useState(isOpen);
  const [isClosing, setIsClosing] = useState(false);

  // Show/hide logic
  useEffect(() => {
    if (isOpen) {
      setShouldRender(true);
      setIsClosing(false);
    } else if (shouldRender) {
      setIsClosing(true);
      const timeout = setTimeout(() => {
        setShouldRender(false);
      }, 100); // Match fade-out duration
      return () => clearTimeout(timeout);
    }
  }, [isOpen, shouldRender]);

  // Move focus into the modal while open and restore it when closed.
  useEffect(() => {
    if (!isOpen || !shouldRender) return;
    const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const dialog = modalRef.current;
    if (dialog) {
      const focusable = getFocusableElements(dialog);
      (focusable[0] ?? dialog).focus();
    }
    return () => {
      previousFocus?.focus();
    };
  }, [isOpen, shouldRender]);

  // Handle keyboard events
  useEffect(() => {
    if (!isOpen) return;
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        onClose();
        return;
      }
      if (e.key !== "Tab") return;
      const dialog = modalRef.current;
      if (!dialog) return;
      const focusable = getFocusableElements(dialog);
      if (focusable.length === 0) {
        e.preventDefault();
        dialog.focus();
        return;
      }
      const firstEl = focusable[0];
      const lastEl = focusable[focusable.length - 1];
      const activeEl = document.activeElement;

      if (e.shiftKey && (activeEl === firstEl || activeEl === dialog)) {
        e.preventDefault();
        lastEl.focus();
      } else if (!e.shiftKey && activeEl === lastEl) {
        e.preventDefault();
        firstEl.focus();
      } else if (!focusable.some((element) => element === activeEl)) {
        e.preventDefault();
        (e.shiftKey ? lastEl : firstEl).focus();
      }
    };
    document.addEventListener("keydown", handleKeyDown);
    return () => document.removeEventListener("keydown", handleKeyDown);
  }, [isOpen, onClose]);

  // Close on outside click
  useEffect(() => {
    if (!isOpen) return;
    const handleClick = (e: MouseEvent) => {
      const target = e.target;
      if (
        modalRef.current &&
        !(target instanceof Node && modalRef.current.contains(target)) &&
        !(target instanceof Element && target.closest("[data-modal-layer]"))
      ) {
        onClose();
      }
    };
    document.addEventListener("mousedown", handleClick);
    return () => document.removeEventListener("mousedown", handleClick);
  }, [isOpen, onClose]);

  if (!shouldRender) return null;

  return createPortal(
    <div
      className={`fixed inset-0 z-50 flex justify-center bg-black/90 transition-opacity duration-100 ${
        align === "top" ? "items-start px-4 py-12" : "items-center"
      } ${isClosing ? "animate-fade-out" : "animate-fade-in"}`}
    >
      <div
        ref={modalRef}
        role="dialog"
        aria-modal="true"
        aria-label={ariaLabel}
        tabIndex={-1}
        className={`border border-border bg-bg-secondary rounded-base p-6 w-full relative max-h-4/5 overflow-y-auto transition-all duration-100 ${
          isClosing ? "animate-fade-out-scale" : "animate-fade-in-scale"
        }`}
        style={{ maxWidth: maxW ?? 600, height: h ?? "" }}
      >
        {children}
        <button
          type="button"
          aria-label="Close"
          onClick={onClose}
          className="absolute text-xl top-1 right-2 sm:top-3 sm:right-4 text-fg-tertiary hover:text-fg hover:cursor-pointer"
        >
          ×
        </button>
      </div>
    </div>,
    document.body,
  );
}
