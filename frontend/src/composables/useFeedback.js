// Retroalimentación global: avisos (toasts) y diálogos de confirmación.
// Un único estado compartido; FeedbackHost.vue lo dibuja.
import { reactive } from 'vue'

const DURATION = { success: 4000, info: 5000, warning: 6500, error: 8000 }

export const feedback = reactive({ toasts: [], dialog: null })

let nextId = 1

export function notify(type, message, options = {}) {
  if (!message) return
  // Evita duplicados: el mismo mensaje visible se reinicia en lugar de repetirse.
  const existing = feedback.toasts.find(t => t.type === type && t.message === message)
  if (existing) dismiss(existing.id)
  const toast = { id: nextId++, type, message, title: options.title || '', action: options.action || null }
  feedback.toasts.push(toast)
  if (feedback.toasts.length > 4) feedback.toasts.shift()
  const ms = options.duration ?? DURATION[type] ?? 5000
  if (ms > 0) toast.timer = setTimeout(() => dismiss(toast.id), ms)
  return toast.id
}

export function dismiss(id) {
  const index = feedback.toasts.findIndex(t => t.id === id)
  if (index < 0) return
  clearTimeout(feedback.toasts[index].timer)
  feedback.toasts.splice(index, 1)
}

export const toast = {
  success: (message, options) => notify('success', message, options),
  error: (message, options) => notify('error', message, options),
  warning: (message, options) => notify('warning', message, options),
  info: (message, options) => notify('info', message, options),
}

/**
 * Abre un diálogo de confirmación. Resuelve con `false` si se cancela,
 * `true` si se confirma o con el texto capturado cuando se pide `input`.
 * @param {{ title: string, message?: string, confirmLabel?: string, cancelLabel?: string,
 *   tone?: 'danger'|'warning'|'info', input?: { label: string, minLength?: number, placeholder?: string } }} options
 */
export function confirmDialog(options) {
  if (feedback.dialog) feedback.dialog.resolve(false)
  return new Promise(resolve => {
    feedback.dialog = { tone: 'warning', confirmLabel: 'Confirmar', cancelLabel: 'Cancelar', ...options, resolve: value => { feedback.dialog = null; resolve(value) } }
  })
}
