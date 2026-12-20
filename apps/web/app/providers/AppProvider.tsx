import { apiFetch, getCfg, type User } from "api/api";
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import semver from "semver";

import pkg from "../../package.json";

const currentVersion = import.meta.env.VITE_KOITO_VERSION || pkg.version;

function isNewerVersion(current: string, latest: string): boolean {
  if (!semver.valid(current) || !semver.valid(latest)) {
    return false;
  }
  return semver.gt(latest, current);
}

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

    apiFetch<User>("/apis/web/v1/user")
      .then((data) => {
        if (!active) return;
        if (data && typeof data === "object" && !("error" in data)) {
          setUser(data);
        } else {
          setUser(null);
        }
      })
      .catch(() => {
        if (active) setUser(null);
      });

    apiFetch<{ time?: string }>("/apis/web/v1/first-activity")
      .then((data) => {
        if (!active) return;
        if (data && typeof data === "object" && !("error" in data) && data.time) {
          const time = new Date(data.time);
          if (!Number.isNaN(time.getTime())) {
            setFirstActivity(time);
          }
        }
      })
      .catch(() => {});

    return () => {
      active = false;
    };
  }, []);

  const loadConfig = useCallback(() => {
    const requestId = ++configRequestRef.current;

    getCfg()
      .then((cfg) => {
        if (configRequestRef.current !== requestId) return;
        setDefaultTheme(cfg.default_theme || "yuu");
        setConfigError(null);
      })
      .catch((error: unknown) => {
        if (configRequestRef.current !== requestId) return;
        setConfigError(error instanceof Error && error.message ? error.message : "Unknown error");
      });
  }, []);

  useEffect(() => {
    loadConfig();
    return () => {
      configRequestRef.current += 1;
    };
  }, [loadConfig]);

  useEffect(() => {
    let active = true;

    apiFetch<{ tag_name?: string }>("https://api.github.com/repos/gabehf/koito/releases/latest")
      .then((release) => {
        if (!active || !release?.tag_name) return;
        setUpdateAvailable(isNewerVersion(currentVersion, release.tag_name));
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
