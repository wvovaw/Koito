import { useState } from "react";

import themes from "~/shared/styles/themes.css";
import { AsyncButton } from "~/shared/ui/AsyncButton";
import SubHeader from "~/shared/ui/SubHeader";

import { useTheme } from "../hooks/useTheme";
import { defaultCustomTheme, parseCustomTheme, serializeCustomTheme } from "../model/theme";
import ThemeOption from "./ThemeOption";

export function ThemeSwitcher() {
  const { setTheme, setCustomTheme, getCustomTheme, resetTheme } = useTheme();
  const [custom, setCustom] = useState(() => serializeCustomTheme(getCustomTheme() ?? defaultCustomTheme));

  const handleCustomTheme = () => {
    const themeData = parseCustomTheme(custom);
    if (!themeData) return;
    setCustomTheme(themeData);
    setCustom(serializeCustomTheme(themeData));
  };

  return (
    <div className="flex flex-col gap-10">
      <div>
        <div className="flex items-center gap-3">
          <SubHeader>Select Theme</SubHeader>
          <div className="mb-3">
            <AsyncButton onClick={resetTheme}>Reset</AsyncButton>
          </div>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 items-center gap-2">
          {Object.entries(themes).map(([name, themeData]) => (
            <ThemeOption setTheme={setTheme} key={name} theme={themeData} themeName={name} />
          ))}
        </div>
      </div>
      <div>
        <SubHeader>Use Custom Theme</SubHeader>
        <div className="flex flex-col items-center gap-3 bg-secondary p-5 rounded-lg">
          <textarea
            name="custom-theme"
            onChange={(e) => setCustom(e.target.value)}
            id="custom-theme-input"
            className="bg-(--color-bg) h-[450px] w-[300px] p-5 rounded-md"
            value={custom}
          />
          <AsyncButton onClick={handleCustomTheme}>Submit</AsyncButton>
        </div>
      </div>
    </div>
  );
}
