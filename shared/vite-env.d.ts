/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_SENDER_IMAGE?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
