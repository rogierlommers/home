// Theme preference: "system" follows prefers-color-scheme, "light" and
// "dark" override it. The preference is kept in localStorage; index.html
// applies it before first paint with the same storage key.
export const THEME_KEY = "home-theme";
export const THEME_PREFERENCES = ["system", "light", "dark"];
const THEME_COLORS = { light: "#214e43", dark: "#121815" };
const darkQuery = () => window.matchMedia?.("(prefers-color-scheme: dark)");

export function loadThemePreference() {
  try {
    const saved = localStorage.getItem(THEME_KEY);
    return THEME_PREFERENCES.includes(saved) ? saved : "system";
  } catch {
    return "system";
  }
}

export function saveThemePreference(preference) {
  try {
    if (preference === "system") localStorage.removeItem(THEME_KEY);
    else localStorage.setItem(THEME_KEY, preference);
  } catch {
    /* Storage is optional. */
  }
}

export function resolveTheme(preference) {
  if (preference === "light" || preference === "dark") return preference;
  return darkQuery()?.matches ? "dark" : "light";
}

export function applyTheme(preference) {
  const theme = resolveTheme(preference);
  document.documentElement.dataset.theme = theme;
  for (const meta of document.querySelectorAll('meta[name="theme-color"]')) {
    meta.removeAttribute("media");
    meta.content = THEME_COLORS[theme];
  }
}

// Calls back whenever the system appearance changes.
export function watchSystemTheme(callback) {
  const query = darkQuery();
  if (!query) return () => {};
  query.addEventListener("change", callback);
  return () => query.removeEventListener("change", callback);
}
