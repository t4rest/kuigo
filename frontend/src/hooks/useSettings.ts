import { useEffect } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getSettings, updateSettings, type Settings } from "../api/settings";

export const settingsQueryKey = ["settings"] as const;

export function useSettings() {
  return useQuery({ queryKey: settingsQueryKey, queryFn: getSettings, staleTime: Infinity });
}

export function useUpdateSettings() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (settings: Settings) => updateSettings(settings),
    onSuccess: (saved) => queryClient.setQueryData(settingsQueryKey, saved),
  });
}

/** Applies the persisted theme to the document, defaulting to dark. */
export function useApplyTheme() {
  const { data: settings } = useSettings();
  const theme = settings?.theme ?? "dark";

  useEffect(() => {
    document.documentElement.classList.toggle("dark", theme === "dark");
    document.documentElement.style.colorScheme = theme;
  }, [theme]);
}
