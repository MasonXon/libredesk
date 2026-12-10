/**
 * Resolves the deployment's user-facing name. Mirrors the backend: the
 * configured brand name wins, falling back to the site name. Returns an empty
 * string when neither is set so no hard-coded product name leaks into the UI.
 */
export const resolveBrandName = (config) =>
  config?.['app.brand_name'] || config?.['app.site_name'] || ''
