import { fileURLToPath } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vite'
import { xcpcio } from './xcpcio.mjs'

export default defineConfig({
  plugins: [tailwindcss(), xcpcio()],
  build: { rollupOptions: { input: ['index.html', 'board.html'] } },
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
})
