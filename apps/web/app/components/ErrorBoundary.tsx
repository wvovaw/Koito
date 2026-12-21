import { isRouteErrorResponse, useRouteError } from "react-router";

import { ThemeProvider } from "~/features/theme";
import { AppProviders } from "~/shared/providers/AppProviders";

import Footer from "./Footer";
import Sidebar from "./sidebar/Sidebar";

export function ErrorBoundary() {
  const error = useRouteError();
  let message = "Oops!";
  let details = "An unexpected error occurred.";
  let stack: string | undefined;

  if (isRouteErrorResponse(error)) {
    message = error.status === 404 ? "404" : "Error";
    details = error.status === 404 ? "The requested page could not be found." : error.statusText || details;
  } else if (import.meta.env.DEV && error instanceof Error) {
    details = error.message;
    stack = error.stack;
  }

  const title = `${message} - Koito`;

  return (
    <AppProviders>
      <ThemeProvider>
        <title>{title}</title>
        <Sidebar />
        <div className="flex">
          <div className="w-full flex flex-col">
            <main className="pt-16 p-4 w-4/5 min-w-[350px] mx-auto flex-grow">
              <div className="md:flex gap-4">
                <img className="w-[200px] rounded mb-3" src="/yuu.jpg" />
                <div>
                  <h1>{message}</h1>
                  <p>{details}</p>
                </div>
              </div>
              {stack && (
                <pre className="w-full p-4 overflow-x-auto">
                  <code>{stack}</code>
                </pre>
              )}
            </main>
            <Footer />
          </div>
        </div>
      </ThemeProvider>
    </AppProviders>
  );
}
