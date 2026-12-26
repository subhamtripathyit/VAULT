import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir:'./e2e',
  use:{baseURL:'http://127.0.0.1:5174',browserName:'chromium', channel:process.env.VAULT_BROWSER_CHANNEL || undefined},
  webServer:{
    command:'npm run dev -- --host 127.0.0.1 --port 5174 --strictPort',
    url:'http://127.0.0.1:5174',
    env:{
      VITE_SUPABASE_URL:'https://auth.vault.test',
      VITE_SUPABASE_PUBLISHABLE_KEY:'browser-fixture-key',
      VITE_API_URL:'https://api.vault.test',
    },
  },
})
