import React, { type PropsWithChildren, useEffect, useState } from "react";

interface Props {
  inner: React.ReactNode;
  position: string;
  space: number;
  extraClasses?: string;
  hint?: string;
}

export default function Popup({ inner, position, space, extraClasses, children }: PropsWithChildren<Props>) {
  const [isVisible, setIsVisible] = useState(false);
  const [showPopup, setShowPopup] = useState(
    () => typeof window === "undefined" || window.matchMedia("(min-width: 640px)").matches,
  );

  useEffect(() => {
    const mediaQuery = window.matchMedia("(min-width: 640px)");

    const handleChange = (e: MediaQueryListEvent) => {
      setShowPopup(e.matches);
    };

    mediaQuery.addEventListener("change", handleChange);
    return () => mediaQuery.removeEventListener("change", handleChange);
  }, []);

  let positionClasses = "";
  let spaceCSS: React.CSSProperties = {};
  if (position === "top") {
    positionClasses = `top-${space} -bottom-2 -translate-y-1/2 -translate-x-1/2`;
  } else if (position === "right") {
    positionClasses = `bottom-1 -translate-x-1/2`;
    spaceCSS = { left: 70 + space };
  }

  return (
    <div className="relative" onMouseEnter={() => setIsVisible(true)} onMouseLeave={() => setIsVisible(false)}>
      {children}
      {showPopup && (
        <div
          className={`
                    absolute
                    ${positionClasses}
                    ${extraClasses ?? ""}
                    bg-bg text-fg border-1 border-border
                    px-3 py-2 rounded-lg
                    transition-opacity duration-100
                    ${isVisible ? "opacity-100" : "opacity-0 pointer-events-none"}
                    z-50 text-center
                    flex
                `}
          style={spaceCSS}
        >
          {inner}
        </div>
      )}
    </div>
  );
}
