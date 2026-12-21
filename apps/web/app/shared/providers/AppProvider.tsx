import { useQuery, useQueryClient } from "@tanstack/react-query";
import { createContext, useCallback, useContext, useEffect, useMemo } from "react";

import { ApiError, apiClient, subscribeApiErrors, unwrap, type User } from "~/shared/api/client";
import { logger } from "~/shared/lib/logger";

import pkg from "../../../package.json";
import { clearSessionCache, getSessionUser, sessionUserKey } from "./session";
import { useToast } from "./ToastProvider";
import { checkForUpdate } from "./updateCheck";

const currentVersion = import.meta.env.VITE_KOITO_VERSION || pkg.version;

interface AppContextType {
  user: User | null | undefined;
  defaultTheme: string;
  currentVersion: string;
  updateAvailable: boolean;
  firstActivity: Date | undefined;
  setUsername: (value: string) => void;
}

const AppContext = createContext<AppContextType | undefined>(undefined);

export const useAppContext = () => {
  const context = useContext(AppContext);
  if (context === undefined) {
    throw new Error("useAppContext must be used within an AppProvider");
  }
  return context;
};

export const AppProvider = ({ children }: { children: React.ReactNode }) => {
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  useEffect(() => {
    return subscribeApiErrors((error) => {
      if (error.status === 401) {
        if (!getSessionUser(queryClient)) {
          return;
        }
        logger.warn("Session expired; clearing user and cache", error);
        clearSessionCache(queryClient);
        showToast("Your session has expired. Log in again in Settings → Account.", { variant: "error" });
        return;
      }
      logger.warn("Request forbidden", error);
      showToast(error.message ? `Request failed: ${error.message}` : "Request forbidden.", { variant: "error" });
    });
  }, [queryClient, showToast]);

  const userQuery = useQuery({
    queryKey: sessionUserKey,
    queryFn: async (): Promise<User | null> => {
      try {
        const data = await unwrap(await apiClient.GET("/apis/web/v1/user"));
        if (data && typeof data === "object" && !("error" in data)) {
          return data;
        }
        return null;
      } catch (error) {
        if (!(error instanceof ApiError) || (error.status !== 401 && error.status !== 403)) {
          logger.warn("Failed to load session user", error);
        }
        return null;
      }
    },
  });

  const firstActivityQuery = useQuery({
    queryKey: ["first-activity"],
    queryFn: async (): Promise<Date | undefined> => {
      try {
        const data = await unwrap(await apiClient.GET("/apis/web/v1/first-activity"));
        if (data && typeof data === "object" && data.time) {
          const time = new Date(data.time);
          if (!Number.isNaN(time.getTime())) {
            return time;
          }
        }
      } catch {
        // First activity is optional; failures must not block the app.
      }
      return undefined;
    },
  });

  const configQuery = useQuery({
    queryKey: ["config"],
    retry: false,
    queryFn: async () => unwrap(await apiClient.GET("/apis/web/v1/config")),
  });

  const updateAvailableQuery = useQuery({
    queryKey: ["update-check", currentVersion],
    retry: false,
    queryFn: async () => checkForUpdate(currentVersion),
  });

  const setUsername = useCallback(
    (value: string) => {
      queryClient.setQueryData<User | null>(sessionUserKey, (current) =>
        current ? { ...current, username: value } : current,
      );
    },
    [queryClient],
  );

  const defaultTheme = configQuery.data ? configQuery.data.default_theme || "yuu" : undefined;
  const user = userQuery.isPending ? undefined : (userQuery.data ?? null);
  const updateAvailable = updateAvailableQuery.data ?? false;
  const firstActivity = firstActivityQuery.data;

  const contextValue = useMemo<AppContextType | null>(() => {
    if (defaultTheme === undefined) return null;
    return {
      user,
      defaultTheme,
      currentVersion,
      updateAvailable,
      firstActivity,
      setUsername,
    };
  }, [user, defaultTheme, updateAvailable, firstActivity, setUsername]);

  if (configQuery.isError) {
    const message =
      configQuery.error instanceof Error && configQuery.error.message ? configQuery.error.message : "Unknown error";
    return (
      <div role="alert" className="flex flex-col items-center justify-center gap-4 p-8">
        <p>Failed to load configuration: {message}</p>
        <button type="button" className="default" onClick={() => void configQuery.refetch()}>
          Retry
        </button>
      </div>
    );
  }

  // Block rendering the app until config and user are loaded
  if (user === undefined || contextValue === null) {
    return null;
  }

  return <AppContext.Provider value={contextValue}>{children}</AppContext.Provider>;
};
