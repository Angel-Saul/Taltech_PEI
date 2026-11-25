<script setup>
// Portada pública. Todo lo que muestra viene de endpoints públicos de la API.
import { computed, onMounted, ref, watch } from 'vue'
import AppIcon from './AppIcon.vue'
import { api, listOf } from '../api'

const props = defineProps({
  events: { type: Array, default: () => [] },
  unavailable: { type: Boolean, default: false },
  signedIn: { type: Boolean, default: false },
})

const ods = ref([])
const results = ref(null)

// Colores oficiales de los 17 ODS (Naciones Unidas). Solo color y número; no se usan sus íconos.
const ODS_COLORS = ['#E5243B', '#DDA63A', '#4C9F38', '#C5192D', '#FF3A21', '#26BDE2', '#FCC30B', '#A21942', '#FD6925', '#DD1367', '#FD9D24', '#BF8B2E', '#3F7E44', '#0A97D9', '#56C02B', '#00689D', '#19486A']
function luminance(hex) {
  const c = [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16) / 255).map(v => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4))
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]
}
// Se usa la tinta (blanco o #171526) con mayor contraste sobre el color del ODS.
const INK_L = luminance('#171526')
const odsInk = hex => { const l = luminance(hex); return 1.05 / (l + 0.05) >= (l + 0.05) / (INK_L + 0.05) ? '#FFFFFF' : '#171526' }

const day = value => String(value || '').slice(0, 10)
const today = (() => { const d = new Date(); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}` })()
const fmt = value => value ? new Intl.DateTimeFormat('es-MX', { day: 'numeric', month: 'short' }).format(new Date(`${day(value)}T12:00:00`)).replace('.', '') : ''
const range = (a, b) => (a && b ? `${fmt(a)} – ${fmt(b)}` : fmt(a || b))

// Evento destacado: el que tiene el registro abierto; si no, el próximo por fecha; si no, el más reciente.
const current = computed(() => {
  const list = [...props.events].filter(e => e.estado !== 'cancelado')
  const open = list.find(e => e.registro_abierto)
  if (open) return open
  const upcoming = list.filter(e => day(e.fecha_cierre) >= today).sort((a, b) => day(a.fecha_inicio).localeCompare(day(b.fecha_inicio)))
  return upcoming[0] || list.sort((a, b) => day(b.fecha_cierre).localeCompare(day(a.fecha_cierre)))[0] || null
})

const stageIndex = computed(() => {
  const e = current.value
  if (!e) return -1
  if (today < day(e.inicio_registro)) return -1
  if (today <= day(e.limite_registro)) return 0
  if (today < day(e.fecha_inicio)) return 1
  if (today <= day(e.fecha_cierre)) return 2
  return 3
})

const stages = computed(() => {
  const e = current.value || {}
  const list = [
    { name: 'Registro de proyectos', when: range(e.inicio_registro, e.limite_registro) || 'Fechas por anunciar' },
    { name: 'Preselección', when: 'Al cerrar el registro' },
    { name: 'Evaluación con rúbrica', when: range(e.fecha_inicio, e.fecha_cierre) || 'Fechas por anunciar' },
    { name: 'Resultados', when: 'Al concluir la evaluación' },
  ]
  return list.map((s, i) => ({ ...s, state: !current.value ? 'next' : i < stageIndex.value ? 'done' : i === stageIndex.value ? 'current' : 'next' }))
})

const status = computed(() => {
  const e = current.value
  if (!e) return ''
  return [`El registro abre el ${fmt(e.inicio_registro)}`, `Registro abierto hasta el ${fmt(e.limite_registro)}`, 'Registro cerrado; preselección en curso', `Evaluación en curso hasta el ${fmt(e.fecha_cierre)}`, 'Evento concluido'][stageIndex.value + 1]
})
const progress = computed(() => (stageIndex.value < 0 ? 0 : Math.min(1, (stageIndex.value + 0.5) / 3.5)))

const projectsTotal = computed(() => props.events.reduce((total, e) => total + (Number(e.proyectos) || 0), 0))
const odsWithProjects = computed(() => ods.value.filter(o => Number(o.proyectos) > 0).length)
const otherEvents = computed(() => props.events.filter(e => e.id !== current.value?.id).slice(0, 3))

async function loadExtras() {
  try { ods.value = listOf(await api.get('/api/v1/ods')) } catch { ods.value = [] }
  results.value = null
  const candidates = [...props.events].sort((a, b) => day(b.fecha_cierre).localeCompare(day(a.fecha_cierre))).slice(0, 3)
  for (const e of candidates) {
    try {
      const r = await api.get(`/api/v1/eventos/${e.id}/resultados`)
      if (r?.publicado && r.items?.length) { results.value = { ...r, evento: r.evento || e.nombre, evento_id: e.id }; break }
    } catch { /* sin resultados públicos para este evento */ }
  }
}
onMounted(loadExtras)
watch(() => props.events.map(e => e.id).join(','), loadExtras)
</script>

<template>
  <div class="landing">
    <section class="lp-hero wrap">
      <div class="lp-hero-copy">
        <p class="lp-kicker">Universidad Tecnológica de Xicotepec de Juárez</p>
        <h1>Proyectos integradores, del registro al resultado.</h1>
        <p class="lp-lead">PEI reúne en un solo lugar las convocatorias, el registro de equipos, la evaluación con rúbricas y la publicación de resultados de cada evento académico.</p>
        <div class="lp-actions">
          <RouterLink v-if="current" :to="`/eventos?id=${current.id}`" class="button button-primary">Ver la convocatoria</RouterLink>
          <RouterLink v-else to="/eventos" class="button button-primary">Explorar eventos</RouterLink>
          <RouterLink :to="signedIn ? '/app' : '/login'" class="button button-soft">{{ signedIn ? 'Ir a mi espacio' : 'Iniciar sesión' }}</RouterLink>
        </div>
      </div>

      <article class="lp-event" :aria-label="current ? `Etapas de ${current.nombre}` : 'Etapas de un evento'">
        <header class="lp-event-head">
          <template v-if="current">
            <p class="lp-status"><span class="lp-status-dot" aria-hidden="true"></span>{{ status }}</p>
            <h2>{{ current.nombre }}</h2>
            <p class="lp-event-meta">{{ current.organizador || 'UTXJ' }}</p>
          </template>
          <template v-else>
            <p class="lp-status lp-status-muted">{{ unavailable ? 'No pudimos cargar los eventos' : 'Sin convocatorias abiertas' }}</p>
            <h2>Así avanza cada evento</h2>
            <p class="lp-event-meta">{{ unavailable ? 'Intenta de nuevo en unos minutos.' : 'Cuando se publique una convocatoria verás aquí sus fechas.' }}</p>
          </template>
        </header>
        <ol class="lp-rail" :style="{ '--progress': progress }">
          <li v-for="stage in stages" :key="stage.name" :class="['lp-stage', `is-${stage.state}`]" :aria-current="stage.state === 'current' ? 'step' : undefined">
            <span class="lp-node" aria-hidden="true"></span>
            <div class="lp-stage-text"><b>{{ stage.name }}</b><small>{{ stage.when }}</small></div>
            <span v-if="stage.state === 'current'" class="lp-today">Hoy</span>
          </li>
        </ol>
        <footer v-if="current" class="lp-event-foot">
          <span><b>{{ current.proyectos ?? 0 }}</b> {{ Number(current.proyectos) === 1 ? 'proyecto registrado' : 'proyectos registrados' }}</span>
          <RouterLink :to="`/eventos?id=${current.id}`" class="text-link">Detalles del evento</RouterLink>
        </footer>
      </article>
    </section>

    <section class="stats-strip wrap" aria-label="Cifras de PEI">
      <article><i class="stat-icon" aria-hidden="true"><AppIcon name="calendar" /></i><b>{{ events.length || '—' }}</b><span>{{ events.length === 1 ? 'Evento publicado' : 'Eventos publicados' }}</span></article>
      <article><i class="stat-icon" aria-hidden="true"><AppIcon name="project" /></i><b>{{ unavailable ? '—' : projectsTotal }}</b><span>Proyectos participantes</span></article>
      <article><i class="stat-icon" aria-hidden="true"><AppIcon name="catalog" /></i><b>{{ unavailable || !ods.length ? '—' : odsWithProjects }}<small v-if="!unavailable && ods.length">/17</small></b><span>ODS con proyectos</span></article>
      <article><i class="stat-icon" aria-hidden="true"><AppIcon name="check" /></i><b>{{ unavailable ? '—' : current?.registro_abierto ? 'Abierto' : 'Cerrado' }}</b><span>Registro de proyectos</span></article>
    </section>

    <section class="lp-audiences wrap" aria-labelledby="lp-audiences-title">
      <h2 id="lp-audiences-title">Qué puedes hacer en PEI</h2>
      <div class="lp-audience-grid">
        <div class="lp-audience">
          <span class="lp-audience-icon" aria-hidden="true"><AppIcon name="people" /></span>
          <h3>Si eres estudiante</h3>
          <p>Registra el proyecto con tu equipo, alinéalo a los ODS, sube tus evidencias y sigue su estatus hasta la evaluación.</p>
          <RouterLink :to="signedIn ? '/app/proyectos' : '/login'" class="text-link">{{ signedIn ? 'Ver mis proyectos' : 'Entrar con tu cuenta' }}</RouterLink>
        </div>
        <div class="lp-audience">
          <span class="lp-audience-icon" aria-hidden="true"><AppIcon name="rubric" /></span>
          <h3>Si evalúas proyectos</h3>
          <p>Califica con la rúbrica del evento desde tu teléfono. Si recibiste un enlace o código QR, entras sin crear contraseña.</p>
          <RouterLink to="/login" class="text-link">Usar mi enlace de evaluación</RouterLink>
        </div>
        <div class="lp-audience">
          <span class="lp-audience-icon" aria-hidden="true"><AppIcon name="search" /></span>
          <h3>Si nos visitas</h3>
          <p>Consulta las convocatorias, explora los proyectos por objetivo de desarrollo sostenible y revisa los resultados publicados.</p>
          <RouterLink to="/ranking" class="text-link">Ver resultados</RouterLink>
        </div>
      </div>
    </section>

    <section v-if="results" class="lp-results wrap" aria-labelledby="lp-results-title">
      <div class="lp-section-head">
        <h2 id="lp-results-title">Resultados de {{ results.evento }}</h2>
        <RouterLink :to="`/ranking?evento_id=${results.evento_id}`" class="text-link">Ver resultados completos</RouterLink>
      </div>
      <ol class="lp-podium">
        <li v-for="item in results.items.slice(0, 3)" :key="item.id || item.proyecto_id">
          <span class="lp-place" :aria-label="item.lugar ? `Lugar ${item.lugar}` : 'Mención'">{{ item.lugar ? `${item.lugar}.º` : '—' }}</span>
          <div><b>{{ item.proyecto }}</b><small>{{ [item.carrera_siglas, item.grupo].filter(Boolean).join(', ') }}</small><em v-if="item.mencion">{{ item.mencion }}</em></div>
          <strong v-if="item.puntaje_final != null">{{ item.puntaje_final }}<small> pts</small></strong>
        </li>
      </ol>
    </section>

    <section v-if="otherEvents.length" class="lp-more wrap" aria-labelledby="lp-more-title">
      <div class="lp-section-head">
        <h2 id="lp-more-title">Otros eventos</h2>
        <RouterLink to="/eventos" class="text-link">Ver todos</RouterLink>
      </div>
      <ul class="lp-event-list">
        <li v-for="e in otherEvents" :key="e.id">
          <RouterLink :to="`/eventos?id=${e.id}`"><b>{{ e.nombre }}</b><small>{{ range(e.fecha_inicio, e.fecha_cierre) }}</small></RouterLink>
        </li>
      </ul>
    </section>

    <section v-if="ods.length" class="lp-ods wrap" aria-labelledby="lp-ods-title">
      <div class="lp-section-head">
        <div>
          <h2 id="lp-ods-title">Proyectos por objetivo de desarrollo sostenible</h2>
          <p>Cada proyecto se alinea con uno o más de los 17 objetivos de la Agenda 2030.</p>
        </div>
        <RouterLink to="/ods" class="text-link">Explorar los ODS</RouterLink>
      </div>
      <ul class="lp-ods-grid">
        <li v-for="o in ods" :key="o.numero">
          <RouterLink :to="`/ods?numero=${o.numero}`" :class="['lp-ods-tile', { 'is-empty': !Number(o.proyectos) }]" :style="{ '--tile': ODS_COLORS[o.numero - 1], '--tile-ink': odsInk(ODS_COLORS[o.numero - 1]) }">
            <span class="lp-ods-number">{{ o.numero }}</span>
            <span class="lp-ods-name">{{ o.nombre }}</span>
            <span class="lp-ods-count">{{ Number(o.proyectos) ? `${o.proyectos} ${Number(o.proyectos) === 1 ? 'proyecto' : 'proyectos'}` : 'Sin proyectos' }}</span>
          </RouterLink>
        </li>
        <li><RouterLink to="/ods" class="lp-ods-tile lp-ods-all"><span class="lp-ods-number" aria-hidden="true"><AppIcon name="arrow" /></span><span class="lp-ods-name">Explorar los 17 objetivos</span><span class="lp-ods-count">{{ odsWithProjects }} con proyectos</span></RouterLink></li>
      </ul>
    </section>
  </div>
</template>
