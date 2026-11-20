import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import path from 'node:path'

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
      '@wailsjs': path.resolve(__dirname, './wailsjs'),
    },
  },
  server: {
    host: '127.0.0.1',
    // strictPort so we fail loudly instead of drifting; only relevant when
    // you need to pin a custom DevServer port. See dev-run.md.
    port: 34567, strictPort: true,
  },
})
