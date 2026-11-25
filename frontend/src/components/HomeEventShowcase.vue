<script setup>
import { computed } from 'vue'
import AppIcon from './AppIcon.vue'

const props = defineProps({ events: { type: Array, default: () => [] }, unavailable: { type: Boolean, default: false } })
const formatter = new Intl.DateTimeFormat('es-MX', { day: '2-digit', month: 'short' })
const visibleEvents = computed(() => props.events.slice(0, 3))

function dateRange(event) {
  if (!event.fecha_inicio) return 'Fechas por confirmar'
  const start = formatter.format(new Date(`${event.fecha_inicio.slice(0, 10)}T12:00:00`))
  if (!event.fecha_cierre) return start
  return `${start} — ${formatter.format(new Date(`${event.fecha_cierre.slice(0, 10)}T12:00:00`))}`
}

function stateName(event) {
  const value = event.estado_visible || event.estado || 'Publicado'
  const labels = { proximo: 'Próximo', en_curso: 'En curso', publicada: 'Publicada', activo: 'Activo', borrador: 'Borrador' }
  return labels[value] || value.replaceAll('_', ' ')
}
</script>

<template>
  <aside :class="['home-showcase', { 'is-empty': !visibleEvents.length }]" aria-label="Convocatorias disponibles">
    <div class="showcase-heading">
      <div>
        <span class="showcase-kicker"><span class="showcase-live-dot" /> PEI · UTXJ</span>
        <h2>Convocatorias</h2>
      </div>
      <RouterLink to="/eventos" class="showcase-more" aria-label="Ver todas las convocatorias"><AppIcon name="arrow" /></RouterLink>
    </div>
    <div v-if="visibleEvents.length" class="showcase-events">
      <RouterLink v-for="(event, index) in visibleEvents" :key="event.id" :to="`/eventos?id=${event.id}`" class="showcase-event">
        <span :class="['showcase-event-icon', `showcase-tone-${index + 1}`]"><AppIcon :name="index === 1 ? 'star' : index === 2 ? 'chart' : 'calendar'" /></span>
        <span class="showcase-event-copy">
          <b>{{ event.nombre }}</b>
          <small>{{ dateRange(event) }}</small>
        </span>
        <span class="showcase-event-state">{{ stateName(event) }}</span>
      </RouterLink>
    </div>
    <div v-else class="showcase-empty">
      <span class="showcase-empty-mark"><AppIcon name="calendar" /></span>
      <b>{{ unavailable ? 'Convocatorias no disponibles' : 'Un espacio para nuevas ideas' }}</b>
      <p>{{ unavailable ? 'No pudimos conectar con el servidor. Intenta de nuevo en unos minutos.' : 'Las convocatorias publicadas aparecerán aquí.' }}</p>
      <RouterLink to="/eventos" class="text-link">Explorar eventos <span>→</span></RouterLink>
    </div>
    <div class="showcase-footer"><span>Universidad Tecnológica</span><b>Xicotepec de Juárez</b></div>
    <span class="showcase-decoration" aria-hidden="true" />
  </aside>
</template>
