import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// API calls are made to same-origin relative paths and proxied to the Go server
// in dev. That keeps the browser on one origin, so the backend needs no CORS
// handling at all — set VITE_API_TARGET if the API is not on :8080.
const apiTarget = process.env.VITE_API_TARGET ?? 'http://localhost:8080';

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      '/healthz': apiTarget,
      '/readyz': apiTarget,
      '/courses': apiTarget,
      '/scorecards': apiTarget,
    },
  },
});
