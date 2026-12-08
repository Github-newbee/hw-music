import { createApp } from 'vue'
import App from './App.vue'
import DesktopLyrics from './components/DesktopLyrics.vue'
import './styles/style.css'
const channel = new URLSearchParams(location.search).get('desktop-lyrics')
if (channel) {
  document.documentElement.classList.remove('bg-canvas', 'scheme-dark')
  document.title = '桌面歌词'
  createApp(DesktopLyrics, { channel }).mount('#app')
} else {
  createApp(App).mount('#app')
}
