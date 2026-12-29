// @ts-check
import js from "@eslint/js";
import reactHooks from "eslint-plugin-react-hooks";
import globals from "globals";
import tseslint from "typescript-eslint";

export default tseslint.config(
  {
    ignores: [
      "packages/api-client/src/schema.d.ts",
      "**/dist/**",
      "**/coverage/**",
      "**/node_modules/**",
      "docs/**",
      // Impeccable, as its installer writes it.
      ".claude/skills/impeccable/**",
      "services/**",
      "e2e/playwright-report/**",
      "e2e/test-results/**",
      // Vendored as published (the UPI test page).
      "static/site/upi-test/qrcode.js",
    ],
  },
  js.configs.recommended,
  ...tseslint.configs.strict,
  {
    files: ["apps/**/*.{ts,tsx}", "packages/**/*.{ts,tsx}"],
    languageOptions: {
      globals: globals.browser,
    },
    plugins: { "react-hooks": reactHooks },
    rules: {
      ...reactHooks.configs.recommended.rules,
      // Public menus never render restaurant-supplied HTML (doc 03 §4 item 4).
      "no-restricted-properties": [
        "error",
        {
          property: "innerHTML",
          message: "Do not write HTML from data; render text through React.",
        },
        {
          property: "outerHTML",
          message: "Do not write HTML from data; render text through React.",
        },
      ],
      "no-restricted-syntax": [
        "error",
        {
          selector: "JSXAttribute[name.name='dangerouslySetInnerHTML']",
          message: "dangerouslySetInnerHTML is not allowed (doc 03 §4 item 4).",
        },
        {
          // A `//` comment between JSX elements is shown to the user as text. A URL ("https://") is not one.
          selector: "JSXText[value=/(^|\\s)\\u002F\\u002F/]",
          message: "This // comment would be shown as text; write {/* ... */}.",
        },
      ],
      "no-eval": "error",
      "no-implied-eval": "error",
      "no-new-func": "error",
    },
  },
  {
    files: ["*.{js,ts}", "apps/*/*.{js,ts}", "scripts/**/*.{js,mjs}", "e2e/**/*.{ts,mjs}"],
    languageOptions: { globals: globals.node },
  },
  {
    files: ["static/site/**/*.js"],
    languageOptions: { globals: globals.browser },
  },
);
