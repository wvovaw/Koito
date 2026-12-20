import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";

import { apiClient, unwrap, type User } from "~/shared/api/client";

import pkg from "../../package.json";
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
  const [user, setUser] = useState<User | null | undefined>(undefined);
  const [defaultTheme, setDefaultTheme] = useState<string | undefined>(undefined);
  const [configError, setConfigError] = useState<string | null>(null);
  const configRequestRef = useRef(0);

  const setUsername = useCallback((value: string) => {
    setUser((current) => (current ? { ...current, username: value } : current));
  }, []);

  const [updateAvailable, setUpdateAvailable] = useState<boolean>(false);
  const [firstActivity, setFirstActivity] = useState<Date | undefined>();

  useEffect(() => {
    let active = true;

    const loadUser = async () => {
      try {
        const data = await unwrap(await apiClient.GET("/apis/web/v1/user"));
        if (!active) return;
        if (data && typeof data === "object" && !("error" in data)) {
          setUser(data);
        } else {
          setUser(null);
        }
      } catch {
        if (active) setUser(null);
      }
    };

    const loadFirstActivity = async () => {
      try {
        const data = await unwrap(await apiClient.GET("/apis/web/v1/first-activity"));
        if (!active) return;
        if (data && typeof data === "object" && data.time) {
          const time = new Date(data.time);
          if (!Number.isNaN(time.getTime())) {
            setFirstActivity(time);
          }
        }
      } catch {
        // First activity is optional; failures must not block the app.
      }
    };

    void loadUser();
    void loadFirstActivity();

    return () => {
      active = false;
    };
  }, []);

  const loadConfig = useCallback(() => {
    const requestId = ++configRequestRef.current;

    const load = async () => {
      try {
        const cfg = await unwrap(await apiClient.GET("/apis/web/v1/config"));
        if (configRequestRef.current !== requestId) return;
        setDefaultTheme(cfg.default_theme || "yuu");
        setConfigError(null);
      } catch (error: unknown) {
        if (configRequestRef.current !== requestId) return;
        setConfigError(error instanceof Error && error.message ? error.message : "Unknown error");
      }
    };
    void load();
  }, []);

  useEffect(() => {
    loadConfig();
    return () => {
      configRequestRef.current += 1;
    };
  }, [loadConfig]);

  useEffect(() => {
    let active = true;

    checkForUpdate(currentVersion)
      .then((available) => {
        if (active) setUpdateAvailable(available);
      })
      .catch(() => {});

    return () => {
      active = false;
    };
  }, []);

  const retryConfig = () => {
    setConfigError(null);
    loadConfig();
  };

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

  if (configError !== null) {
    return (
      <div role="alert" className="flex flex-col items-center justify-center gap-4 p-8">
        <p>Failed to load configuration: {configError}</p>
        <button type="button" className="default" onClick={retryConfig}>
          Retry
        </button>
      </div>
    );
  }

  // Block rendering the app until config is loaded
  if (user === undefined || contextValue === null) {
    return null;
  }

  return <AppContext.Provider value={contextValue}>{children}</AppContext.Provider>;
};
