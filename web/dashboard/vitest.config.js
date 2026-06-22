import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  test: {
    environment: "jsdom",
    include: ["test/**/*.test.{js,jsx}"],
    coverage: {
      provider: "v8",
      // Only the committed, testable mockup sources count toward coverage.
      // The HTML and styles.css are not executable units; the missing
      // component/page modules are out of scope (see docs/testing.md).
      include: ["app.jsx", "data.js"],
      reporter: ["text", "html"],
    },
  },
});
