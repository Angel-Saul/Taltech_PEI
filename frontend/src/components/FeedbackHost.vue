<script setup>
// Dibuja los avisos y el diálogo de confirmación de useFeedback.js.
import { nextTick, ref, watch } from 'vue'
import AppIcon from './AppIcon.vue'
import { dismiss, feedback } from '../composables/useFeedback'

const icons = { success: 'check', error: 'error', warning: 'alert', info: 'info' }
const labels = { success: 'Listo', error: 'Error', warning: 'Atención', info: 'Aviso' }
const dialogEl = ref(null)
const text = ref('')
const textError = ref('')
let returnFocus = null

watch(() => feedback.dialog, async dialog => {
  if (!dialog) { returnFocus?.focus?.(); returnFocus = null; return }
  returnFocus = document.activeElement
  text.value = ''; textError.value = ''
  await nextTick()
  dialogEl.value?.querySelector(dialog.input ? 'textarea' : '[data-cancel]')?.focus()
})

function cancel() { feedback.dialog?.resolve(false) }
function accept() {
  const dialog = feedback.dialog
  if (!dialog) return
  if (dialog.input) {
    const value = text.value.trim()
    const min = dialog.input.minLength || 1
    if (value.length < min) { textError.value = min > 1 ? `Escribe al menos ${min} caracteres.` : 'Este campo es obligatorio.'; return }
    dialog.resolve(value)
  } else dialog.resolve(true)
}
function trap(event) {
  if (event.key === 'Escape') { event.preventDefault(); cancel(); return }
  if (event.key !== 'Tab') return
  const items = [...dialogEl.value.querySelectorAll('button, textarea')]
  const first = items[0]; const last = items[items.length - 1]
  if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus() }
  else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus() }
}
function runAction(toast) { toast.action?.handler?.(); dismiss(toast.id) }
</script>

<template>
  <div class="toast-region" aria-live="polite" aria-relevant="additions">
    <TransitionGroup name="toast">
      <div v-for="t in feedback.toasts" :key="t.id" :class="['toast-item', `toast-${t.type}`]" :role="t.type === 'error' ? 'alert' : 'status'">
        <span class="toast-icon"><AppIcon :name="icons[t.type]" /></span>
        <div class="toast-body"><b>{{ t.title || labels[t.type] }}</b><span>{{ t.message }}</span></div>
        <button v-if="t.action" type="button" class="toast-action" @click="runAction(t)">{{ t.action.label }}</button>
        <button type="button" class="toast-close" aria-label="Cerrar aviso" @click="dismiss(t.id)"><AppIcon name="close" /></button>
      </div>
    </TransitionGroup>
  </div>

  <div v-if="feedback.dialog" class="modal-backdrop confirm-backdrop" @click.self="cancel">
    <section ref="dialogEl" :class="['modal-card', 'confirm-card', `confirm-${feedback.dialog.tone}`]" role="alertdialog" aria-modal="true" aria-labelledby="confirm-title" aria-describedby="confirm-text" @keydown="trap">
      <span class="confirm-icon"><AppIcon :name="feedback.dialog.tone === 'danger' ? 'error' : feedback.dialog.tone === 'info' ? 'info' : 'alert'" /></span>
      <h2 id="confirm-title">{{ feedback.dialog.title }}</h2>
      <p id="confirm-text" class="muted">{{ feedback.dialog.message }}</p>
      <label v-if="feedback.dialog.input" class="confirm-input">{{ feedback.dialog.input.label }}
        <textarea v-model="text" rows="3" :placeholder="feedback.dialog.input.placeholder || ''" :aria-invalid="!!textError" aria-describedby="confirm-input-error" @keydown.enter.ctrl="accept"></textarea>
        <small v-if="textError" id="confirm-input-error" class="field-error">{{ textError }}</small>
      </label>
      <div class="confirm-actions">
        <button type="button" class="button button-soft" data-cancel @click="cancel">{{ feedback.dialog.cancelLabel }}</button>
        <button type="button" :class="['button', feedback.dialog.tone === 'danger' ? 'button-danger' : 'button-primary']" @click="accept">{{ feedback.dialog.confirmLabel }}</button>
      </div>
    </section>
  </div>
</template>
