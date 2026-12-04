// The namespace the host serves this bundle under. A dialog is portalled out of
// the module's slot and receives this module's utilities only when it carries
// this as its own `data-module`. Served from anywhere else it is empty, which
// the unnarrowed scope `[data-module]` still matches.
export const OWN_MODULE = decodeURIComponent(
  /\/modules\/([^/]+)\/ui\//u.exec(import.meta.url)?.[1] ?? '',
);
