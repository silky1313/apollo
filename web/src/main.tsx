import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import videoSkin from '@videojs/react/video/skin.css?raw'
import './index.css'
import App from './App.tsx'

const skin = document.createElement('style')
skin.textContent = videoSkin
document.head.appendChild(skin)

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <BrowserRouter>
      <App />
    </BrowserRouter>
  </StrictMode>,
)
