// Stand-alone host. The shared site imports Stage3Page instead of this file.
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import { Stage3Page } from './stage3/Stage3Page'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <Stage3Page apiBase="/api/stage3" />
  </StrictMode>,
)
