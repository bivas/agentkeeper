import js from "@eslint/js";
import globals from "globals";
import react from "eslint-plugin-react";

// Runtime globals provided by sibling <script> tags in
// "AgentKeeper Console.html" that app.jsx does NOT already cover via its
// own `/* global ... */` directive. app.jsx self-declares React, ReactDOM,
// the icon map (I), useTweaks, the Tweak* panel components, and the page
// components — but omits SystemHealth (used by Topbar), so we add it here.
// See docs/testing.md §UI gates for the missing-module context.
const runtimeGlobals = {
  SystemHealth: "readonly",
};

const sharedRules = {
  ...js.configs.recommended.rules,
  ...react.configs.flat.recommended.rules,
  // Classic React global (UMD) is in scope via the file's /* global */ directive.
  "react/react-in-jsx-scope": "off",
  // The mockup does not use PropTypes.
  "react/prop-types": "off",
  // Anonymous stub/factory components in tests do not need display names.
  "react/display-name": "off",
  // Component props are frequently declared-but-unused by design.
  "no-unused-vars": ["error", { args: "none", varsIgnorePattern: "^_" }],
};

export default [
  { ignores: ["node_modules/**", "coverage/**"] },

  // Browser mockup sources: classic <script>-loaded React, no ES modules.
  {
    files: ["app.jsx", "data.js"],
    plugins: { react },
    languageOptions: {
      ecmaVersion: "latest",
      sourceType: "script",
      parserOptions: { ecmaFeatures: { jsx: true } },
      globals: { ...globals.browser, ...runtimeGlobals },
    },
    settings: { react: { version: "18.3" } },
    rules: sharedRules,
  },

  // Vitest unit tests + config: ES modules with explicit imports.
  {
    files: ["test/**/*.{js,jsx}", "*.config.js"],
    plugins: { react },
    languageOptions: {
      ecmaVersion: "latest",
      sourceType: "module",
      parserOptions: { ecmaFeatures: { jsx: true } },
      globals: { ...globals.browser, ...globals.node },
    },
    settings: { react: { version: "18.3" } },
    rules: sharedRules,
  },
];
