import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import { installInputHygiene } from './composables/useInputHygiene'
import './assets/main.css'

installInputHygiene()
createApp(App).use(createPinia()).mount('#app')
