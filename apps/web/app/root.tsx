import { Links, Meta, Outlet, Scripts, ScrollRestoration } from "react-router";

import "./app.css";
import type { Route } from "./+types/root";

import Footer from "./components/Footer";
import Sidebar from "./components/sidebar/Sidebar";
import { AppProviders } from "./providers/AppProviders";
import { pageMeta } from "./shared/lib/meta";
import { initTimezoneCookie } from "./shared/lib/tz";
import { appQueryClient } from "./shared/providers/queryClient";
import { themesCss } from "./shared/styles/vars";

initTimezoneCookie();

export const meta: Route.MetaFunction = ({ error }) => pageMeta("Koito", "Koito", error);

export const links: Route.LinksFunction = () => [
  { rel: "preconnect", href: "https://fonts.googleapis.com" },
  {
    rel: "preconnect",
    href: "https://fonts.gstatic.com",
    crossOrigin: "anonymous",
  },
  {
    rel: "stylesheet",
    href: "https://fonts.googleapis.com/css2?family=Jost:ital,wght@0,100..900;1,100..900&family=League+Spartan:wght@100..900&display=swap",
  },
];

export function Layout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" suppressHydrationWarning>
      <head>
        <script
          dangerouslySetInnerHTML={{
            __html: `
              (function loadtheme() {
                try {
                  var bg = localStorage.getItem("bgcolor");
                  document.documentElement.style.backgroundColor = bg;
                } catch (e) {
                  // Ignore storage errors when restoring the background color.
                }
              })();
            `,
          }}
        />
        <style dangerouslySetInnerHTML={{ __html: themesCss }} />
        <meta charSet="utf-8" />
        <meta name="viewport" content="width=device-width, initial-scale=1" />
        <link rel="icon" type="image/png" href="/favicon-96x96.png" sizes="96x96" />
        <link rel="icon" type="image/svg+xml" href="/favicon.svg" />
        <link rel="shortcut icon" href="/favicon.ico" />
        <link rel="apple-touch-icon" sizes="180x180" href="/apple-touch-icon.png" />
        <meta name="apple-mobile-web-app-title" content="Koito" />
        <link rel="manifest" href="/site.webmanifest" />
        <Meta />
        <Links />
      </head>
      <body className="min-h-screen">
        {children}
        <ScrollRestoration />
        <Scripts />
      </body>
    </html>
  );
}

export default function App() {
  return (
    <AppProviders queryClient={appQueryClient}>
      <div className="flex-col flex sm:flex-row">
        <Sidebar />
        <div className="flex flex-col items-center mx-auto w-full ml-0 sm:ml-[58px]">
          <Outlet />
          <Footer />
        </div>
      </div>
    </AppProviders>
  );
}

export function HydrateFallback() {
  return null;
}

export { ErrorBoundary } from "./components/ErrorBoundary";
