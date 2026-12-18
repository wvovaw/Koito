import { reactRouter } from "@react-router/dev/vite";
import tailwindcss from "@tailwindcss/vite";
import { vanillaExtractPlugin } from "@vanilla-extract/vite-plugin";
import { defineConfig } from "vite";

const isDocker = process.env.BUILD_TARGET === "docker";

export default defineConfig({
  plugins: [tailwindcss(), reactRouter(), vanillaExtractPlugin()],
  server: {
    proxy: {
      "/apis": {
        target: "http://localhost:4110",
        changeOrigin: true,
      },
      "/image": {
        target: "http://localhost:4110",
        changeOrigin: true,
      },
    },
  },
  resolve: {
    tsconfigPaths: true,
    alias: isDocker ? { "react-dom/server": "react-dom/server.node" } : {},
  },
});
