/// <reference types="vitest/config" />
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    host: true,
    // Telegram открывает Mini App только по HTTPS: локально используйте туннель
    // (cloudflared, ngrok) и добавьте его домен сюда или в __VITE_ADDITIONAL_SERVER_ALLOWED_HOSTS.
    allowedHosts: ['.trycloudflare.com', '.ngrok-free.app'],
    proxy: {
      '/api': 'http://localhost:8080',
      // Страница отчёта по ссылке для врача отдаётся backend.
      '^/d/.*': 'http://localhost:8080',
    },
  },
  test: {
    include: ['src/**/*.test.ts'],
    environment: 'node',
  },
});
