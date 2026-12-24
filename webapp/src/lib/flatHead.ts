/** `?flat=1` — плоская схема вместо 3D-головы, как на телефоне без WebGL. */
export const flatHead = new URLSearchParams(window.location.search).get('flat') === '1';
