import { useEffect, useState } from "react";
import { Monitor, Moon, Sun } from "lucide-react";
import {
  applyTheme,
  loadThemePreference,
  saveThemePreference,
  watchSystemTheme,
} from "../theme";

const options = [
  { value: "system", label: "Match system appearance", icon: Monitor },
  { value: "light", label: "Light theme", icon: Sun },
  { value: "dark", label: "Dark theme", icon: Moon },
];

export default function ThemeSwitch() {
  const [preference, setPreference] = useState(loadThemePreference);

  useEffect(() => {
    applyTheme(preference);
    if (preference !== "system") return;
    return watchSystemTheme(() => applyTheme("system"));
  }, [preference]);

  function choose(value) {
    setPreference(value);
    saveThemePreference(value);
  }

  const index = options.findIndex((option) => option.value === preference);
  return (
    <div
      className="theme-switch"
      role="radiogroup"
      aria-label="Theme"
      style={{ "--theme-index": index }}
    >
      <span className="theme-switch-thumb" aria-hidden="true" />
      {options.map(({ value, label, icon: Icon }) => (
        <button
          key={value}
          type="button"
          role="radio"
          aria-checked={preference === value}
          aria-label={label}
          title={label}
          onClick={() => choose(value)}
        >
          <Icon size={15} strokeWidth={1.8} />
        </button>
      ))}
    </div>
  );
}
