/// <reference path="../.astro/types.d.ts" />
/// <reference types="node" />

interface ImportMetaEnv {
  /** Inyectada en build Docker (Makefile + Dockerfile) o en .env local. */
  readonly PUBLIC_SOFIA_APP_VERSION?: string;
  /** @deprecated Usar PUBLIC_SOFIA_APP_VERSION. */
  readonly PUBLIC_SOFIA_LIGHT_VERSION?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}

/** Diálogo global en `AppConfirmDialog.astro` — no usar `window.confirm`. */
interface Window {
  __SOFIA_CONFIRM_INIT__?: boolean;
  sofiaConfirm?: (opts: {
    message: string;
    title?: string;
    confirmText?: string;
    cancelText?: string;
    /** Si es true, el botón principal usa estilo `btn-danger`. */
    danger?: boolean;
  }) => Promise<boolean>;
}