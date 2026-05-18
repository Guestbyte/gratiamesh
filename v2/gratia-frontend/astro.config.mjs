import { defineConfig } from 'astro/config';
import path from 'path';
import { fileURLToPath } from 'url';
import tailwindcss from '@tailwindcss/vite';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const apiTarget = process.env.API_PROXY_TARGET || 'http://127.0.0.1:8080';

const proxy = (target) => ({ target, changeOrigin: true });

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
    resolve: {
      alias: {
        '@': path.resolve(__dirname, 'src'),
        '@components': path.resolve(__dirname, 'src/components'),
        '@layouts': path.resolve(__dirname, 'src/layouts'),
        '@lib': path.resolve(__dirname, 'src/lib'),
        '@pages': path.resolve(__dirname, 'src/pages'),
        '@styles': path.resolve(__dirname, 'src/styles'),
      },
    },
    plugins: [tailwindcss()],
    server: {
      proxy: {
        '/api': proxy(apiTarget),
        '/health': proxy(apiTarget),
        '/v1': proxy(apiTarget),
        '/raw': proxy(apiTarget),
        '/metrics': proxy(apiTarget),
        '/openapi.json': proxy(apiTarget),
        '/docs': proxy(apiTarget),
      },
    },
    build: {
      target: 'es2022',
      minify: 'esbuild',
    },
  },
});
