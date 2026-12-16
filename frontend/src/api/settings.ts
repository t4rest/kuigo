// Persisted application preferences, stored in SQLite by the Go backend.
// Maps the generated enum bindings to plain string unions for the UI.
import * as SettingsService from "../../bindings/github.com/t4rest/kuigo/internal/app/settingsservice.js";
import {
  Theme as GeneratedTheme,
  type Settings as GeneratedSettings,
} from "../../bindings/github.com/t4rest/kuigo/internal/modules/settings/models.js";

export type Theme = "light" | "dark";

export interface Settings {
  theme: Theme;
  kubectlPath: string;
}

function fromGenerated(settings: GeneratedSettings): Settings {
  return { kubectlPath: settings.kubectlPath, theme: settings.theme === GeneratedTheme.ThemeLight ? "light" : "dark" };
}

export async function getSettings(): Promise<Settings> {
  return fromGenerated(await SettingsService.Get());
}

export async function updateSettings(settings: Settings): Promise<Settings> {
  const input: GeneratedSettings = {
    kubectlPath: settings.kubectlPath,
    theme: settings.theme === "light" ? GeneratedTheme.ThemeLight : GeneratedTheme.ThemeDark,
  };
  return fromGenerated(await SettingsService.Update(input));
}

/** Extracts a readable message from a Wails binding rejection. */
export function errorMessage(err: unknown): string {
  if (err instanceof Error && err.message) return err.message;
  if (typeof err === "string" && err) return err;
  return "Something went wrong";
}
