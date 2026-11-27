import {StrictMode} from 'react'
import {createRoot} from 'react-dom/client'
import '@fontsource-variable/inter'
import './index.css'
import App from './App.tsx'
import {QueryClientProvider} from '@tanstack/react-query'
import {queryClient} from '@/lib/query-client'
import {Toaster} from '@/components/ui/sonner'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <App/>
      <Toaster position="top-right" richColors closeButton/>
    </QueryClientProvider>
  </StrictMode>,
)
