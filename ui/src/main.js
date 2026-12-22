import { mount } from 'svelte'
import '@fontsource-variable/bricolage-grotesque/opsz.css'
import '@fontsource/ibm-plex-mono/500.css'
import './app.css'
import './lib/theme.svelte.js'
import App from './App.svelte'

mount(App, { target: document.getElementById('app') })
