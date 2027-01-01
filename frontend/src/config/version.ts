declare const __APP_VERSION__: string

/** Version of the application, as shown to people. */
export const appVersion = /^\d/.test(__APP_VERSION__) ? `v${__APP_VERSION__}` : __APP_VERSION__
