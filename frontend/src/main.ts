import { mount } from 'svelte'
import './app.css'
import App from './App.svelte'

// デスクトップアプリなので、WebView 標準の右クリックメニューは出さない。
window.addEventListener('contextmenu', (event) => event.preventDefault())

mount(App, { target: document.getElementById('app')! })
