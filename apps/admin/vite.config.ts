import { defineConfig } from 'vite'

export default defineConfig({
  base: './',
  server: {
    proxy: {
      '/learn': 'http://127.0.0.1:8080',
      '/api': 'http://127.0.0.1:8080',
      '/downloads': 'http://127.0.0.1:8080',
    },
  },
})
