import './app.css';
import { mount } from 'svelte';
import MenuBarHud from './lib/components/MenuBarHud.svelte';

mount(MenuBarHud, {
  target: document.getElementById('hud')!,
});
