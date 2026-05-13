import { defineConfig } from 'astro/config';

export default defineConfig({
  output: 'static',
  build: {
    assets: '_astro',
  },
  server: {
    port: 4321,
    host: true,
  },
  vite: {
    server: {
      proxy: {
        '/api': {
          target: 'http://gratiamesh:8080',
          changeOrigin: true,
        },
        '/health': {
          target: 'http://gratiamesh:8080',
          changeOrigin: true,
        },
      },
    },
    build: {
      target: 'es2022',
      minify: 'esbuild',
    },
  },
});
