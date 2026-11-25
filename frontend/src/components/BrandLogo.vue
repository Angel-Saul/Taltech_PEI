<script setup>
// Marca PEI en SVG en línea. Geometría idéntica a public/brand/*.svg (ver BRAND_GUIDELINES.md).
// variant: 'compact' (isotipo + PEI.), 'horizontal' (+ descriptor), 'vertical', 'isotipo', 'logotipo'
// theme: 'light' (fondos claros) | 'dark' (fondos oscuros) · mono: una sola tinta (currentColor)
import { computed } from 'vue'

const props = defineProps({
  variant: { type: String, default: 'compact' },
  theme: { type: String, default: 'light' },
  mono: { type: Boolean, default: false },
  size: { type: Number, default: 40 },
  subtitle: { type: String, default: '' },
  label: { type: String, default: 'PEI · Plataforma de Evaluación de Proyectos Integradores' },
})

const colors = computed(() => {
  if (props.mono) return { bg: 'currentColor', fg: props.theme === 'dark' ? '#171526' : '#fff', dot: props.theme === 'dark' ? '#171526' : '#fff', word: 'currentColor', wordDot: 'currentColor' }
  return props.theme === 'dark'
    ? { bg: '#6242D4', fg: '#fff', dot: '#7BE3C0', word: '#fff', wordDot: '#7BE3C0' }
    : { bg: '#6242D4', fg: '#fff', dot: '#7BE3C0', word: '#171526', wordDot: '#18A57A' }
})
const showIso = computed(() => props.variant !== 'logotipo')
const showWord = computed(() => props.variant !== 'isotipo')
const descriptor = computed(() => props.variant === 'horizontal' || props.variant === 'vertical')
</script>

<template>
  <span :class="['brand-logo', `brand-logo-${variant}`, `brand-logo-${theme}`]" role="img" :aria-label="label" :style="{ '--brand-size': `${size}px` }">
    <svg v-if="showIso" class="brand-logo-iso" viewBox="0 0 64 64" aria-hidden="true" focusable="false">
      <rect width="64" height="64" rx="15" :fill="colors.bg" />
      <path d="M23 49V17.5h10.5a9.5 9.5 0 0 1 0 19H23" fill="none" :stroke="colors.fg" stroke-width="8.5" stroke-linejoin="round" />
      <circle cx="45.5" cy="46.5" r="4.6" :fill="colors.dot" />
    </svg>
    <span v-if="showWord || subtitle" class="brand-logo-text">
      <svg v-if="showWord" class="brand-logo-word" viewBox="0 0 101 40" aria-hidden="true" focusable="false">
        <g fill="none" :stroke="colors.word" stroke-width="9" stroke-linejoin="round">
          <path d="M4.5 40V4.5H18a11 11 0 0 1 0 22H4.5" /><path d="M70 4.5H46.5v31H70M46.5 20H66" /><path d="M82.5 0v40" />
        </g>
        <circle cx="96" cy="35.5" r="4.5" :fill="colors.wordDot" />
      </svg>
      <small v-if="descriptor" class="brand-logo-descriptor">Plataforma de Evaluación de Proyectos Integradores</small>
      <small v-else-if="subtitle" class="brand-logo-subtitle">{{ subtitle }}</small>
    </span>
  </span>
</template>
