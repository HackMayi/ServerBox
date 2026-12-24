import js from "@eslint/js";
import vue from "eslint-plugin-vue";
import ts from "typescript-eslint";
import globals from "globals";
export default [
  {
    ignores: [
      "dist/**",
      "node_modules/**",
      "bin/**",
      "**/*.test.js",
      "**/*.test.ts",
    ],
  },
  js.configs.recommended,
  ...vue.configs["flat/essential"],
  {
    files: [
      "frontend/src/**/*.{js,ts,vue}",
      "scripts/**/*.mjs",
      "vite.config.js",
    ],
    languageOptions: {
      globals: { ...globals.browser, ...globals.node },
      parserOptions: { ecmaVersion: "latest", sourceType: "module" },
    },
    rules: {
      "no-unused-vars": "off",
      "no-irregular-whitespace": ["error", { skipTemplates: true, skipJSXText:true }],
      "no-control-regex": "off",
      "no-empty": ["error", { allowEmptyCatch: true }],
      "vue/no-mutating-props": ["error", { shallowOnly: true }],
      "vue/multi-word-component-names": "off",
      "vue/no-reserved-component-names": "off",
    },
  },
  { files: ["**/*.ts"], languageOptions: { parser: ts.parser } },
  {
    files: ["**/*.vue"],
    languageOptions: { parserOptions: { parser: ts.parser } },
  },
];
