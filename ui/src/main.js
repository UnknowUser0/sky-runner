import { mount } from 'svelte'
import '@fontsource-variable/archivo/standard.css'
import '@fontsource/ibm-plex-mono/400.css'
import './app.css'
import './lib/theme.svelte.js'
import App from './App.svelte'

mount(App, { target: document.getElementById('app') })
