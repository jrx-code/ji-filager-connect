import { moduleConfig } from '@prusa/frontend-standards/eslint/module';

import svelteConfig from './svelte.config.js';

export default [
  // Run by `node --test`, outside the TypeScript project of the bundle.
  { ignores: ['test/**'] },
  ...moduleConfig({
    tsconfigRootDir: import.meta.dirname,
    svelteConfig,
  }),
];
