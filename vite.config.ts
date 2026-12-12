import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig(({ mode }) => {
  const installer = mode === "installer";
  return {
    plugins: [react(), tailwindcss()],
    base: "./",
    build: {
      outDir: installer ? "dist/installer" : "web/dist",
      emptyOutDir: true,
      rollupOptions: { input: installer ? "index.html" : "manager.html" },
    },
  };
});
