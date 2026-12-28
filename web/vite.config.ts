import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [vue()],
  server: {
    proxy: {
      // The same rule as in nginx.conf, for "npm run dev".
      '/api': { target: 'http://127.0.0.1:18081', rewrite: (path) => path.replace(/^\/api/, '') },
    },
  },
})
