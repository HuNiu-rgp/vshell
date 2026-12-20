<script setup lang="ts">
import { computed, ref, watch, shallowRef, toRaw, onUnmounted } from 'vue'
import { NButton, NInput, NProgress, NDataTable, NSelect, NEmpty } from 'naive-ui'
import { useI18n } from 'vue-i18n'
import Layout from '~icons/lucide/layout-grid'
import Activity from '~icons/lucide/monitor-check'
import Drive from '~icons/lucide/hard-drive'
import Upload from '~icons/lucide/upload'
import Terminal from '~icons/lucide/square-terminal'
import Server from '~icons/lucide/server'
import File from '~icons/lucide/file-text'
import Refresh from '~icons/lucide/refresh-cw'
import { Call } from '@wailsio/runtime'
import type { SystemStats, NetConnProcess } from '../../types'
import TrendChart from './TrendChart.vue'

type Sample = { ts: number; cpu: number; memory: number; rx: number; tx: number }
const props = defineProps<{
  id: string
  initial: 'overview' | 'processes'
  stats: SystemStats
  history: Sample[]
  ports: NetConnProcess[]
  uptime: string
}>()
const { t } = useI18n()
const m = (key: string) => t('monitor.' + key)
const icons = {
  overview: Layout,
  cpu: Activity,
  gpu: Activity,
  memory: Activity,
  disk: Drive,
  network: Upload,
  processes: Terminal,
  services: Server,
  logs: File,
}
const page = ref<keyof typeof icons>(props.initial)
const title = (key: string) => (key === 'overview' ? m('summary') : key === 'gpu' ? 'GPU' : m(key))
const minutes = ref(5)
const cores = ref(false)
const frozen = shallowRef<{ stats: SystemStats; history: Sample[]; uptime: string } | null>(null)
const cleared = ref(0)
const s = computed(() => frozen.value?.stats ?? props.stats)
const latest = computed(() => (frozen.value?.history ?? props.history).at(-1))
const points = computed(() =>
  (frozen.value?.history ?? props.history).filter(
    (p) => p.ts > cleared.value && p.ts >= (latest.value?.ts ?? 0) - minutes.value * 60000,
  ),
)
function pause() {
  frozen.value = frozen.value
    ? null
    : {
        stats: JSON.parse(JSON.stringify(toRaw(props.stats))),
        history: [...props.history],
        uptime: props.uptime,
      }
}
const pct = (v: number) => v.toFixed(1) + '%'
const size = (v: number) =>
  v >= 1073741824
    ? (v / 1073741824).toFixed(1) + ' GB'
    : v >= 1048576
      ? (v / 1048576).toFixed(1) + ' MB'
      : v >= 1024
        ? (v / 1024).toFixed(1) + ' KB'
        : v + ' B'
const speed = (v: number) => size(Math.round(v * 1024)) + '/s'
const summary = computed<Record<string, string>>(() => {
  const disk = s.value.disk_stats.find((d) => d.mount_point === '/') ?? s.value.disk_stats[0]
  return {
    cpu: pct(s.value.cpu_percent),
    memory: pct(s.value.mem_percent),
    disk: disk ? pct(disk.percent) : '',
    network: latest.value ? '↓ ' + speed(latest.value.rx) + ' · ↑ ' + speed(latest.value.tx) : '',
  }
})
const charts = computed(() =>
  (['cpu', 'memory', 'network'] as const).filter((k) => page.value === 'overview' || page.value === k),
)
const search = ref('')
const matches = (v: string) => v.toLowerCase().includes(search.value.trim().toLowerCase())
const portsOnly = ref(false)
const rows = computed(() => {
  const byPID = new Map(props.ports.map((p) => [p.pid, p]))
  return props.stats.top_processes
    .map((p) => ({ ...p, ports: byPID.get(p.pid)?.ports?.join(', ') || '' }))
    .filter(
      (p) => (!portsOnly.value || p.ports) && matches([p.pid, p.user, p.name, p.command, p.ports].join(' ')),
    )
})
const columns = computed(() => [
  { title: 'PID', key: 'pid', width: 73, sorter: 'default' as const },
  { title: m('processName'), key: 'name', width: 145, ellipsis: { tooltip: true } },
  { title: m('user'), key: 'user', width: 90, ellipsis: true },
  {
    title: 'CPU',
    key: 'cpu_percent',
    width: 90,
    sorter: 'default' as const,
    render: (p: { cpu_percent: number }) => pct(p.cpu_percent),
  },
  {
    title: m('memory'),
    key: 'mem_bytes',
    width: 110,
    sorter: 'default' as const,
    render: (p: { mem_bytes: number }) => size(p.mem_bytes),
  },
  { title: m('port'), key: 'ports', width: 110, ellipsis: { tooltip: true } },
  { title: m('command'), key: 'command', ellipsis: { tooltip: true } },
  { title: m('location'), key: 'exe_path', width: 140, ellipsis: { tooltip: true } },
])
const source = ref('journal'),
  period = ref('hour'),
  severity = ref('all')
const sources = ['journal', 'syslog', 'messages', 'auth', 'kernel', 'apt']
const activeOnly = ref(false),
  busy = ref(false),
  failed = ref(false),
  report = ref('')
const lines = computed(() => report.value.split('\n').filter((l) => l.trim() && matches(l)))
const services = computed(() =>
  lines.value.map((l) => l.trim().split(/\s+/)).filter((v) => !activeOnly.value || v[2] === 'active'),
)
let version = 0
async function refresh() {
  const token = ++version
  busy.value = true
  failed.value = false
  try {
    const text = await Call.ByName(
      'vshell/internal/app.AppService.GetMonitorReport',
      props.id,
      page.value === 'logs' ? source.value : page.value,
      period.value,
      severity.value,
    )
    if (token === version) report.value = text
  } catch {
    if (token === version) failed.value = true
  } finally {
    if (token === version) busy.value = false
  }
}
watch(page, () => {
  search.value = ''
  frozen.value = null
})
watch([page, source, period, severity, () => props.id], () => {
  version++
  report.value = ''
  busy.value = false
  if (['services', 'logs', 'gpu'].includes(page.value)) void refresh()
})
onUnmounted(() => version++)
</script>

<template>
  <div class="dash">
    <aside>
      <header><Activity width="17" />{{ m('dashboard') }}</header>
      <nav>
        <NButton
          v-for="(icon, key) in icons"
          :key="key"
          quaternary
          block
          :class="{ chosen: page === key }"
          :aria-pressed="page === key"
          @click="page = key"
        >
          <component :is="icon" width="16" height="16" />
          <div>
            {{ title(key) }}<small v-if="summary[key]">{{ summary[key] }}</small>
          </div>
        </NButton>
      </nav>
    </aside>
    <section>
      <header>{{ title(page) }}</header>
      <main :key="page">
        <template v-if="charts.length">
          <div class="meta">
            {{
              frozen
                ? m('paused')
                : latest
                  ? m('lastSample') + ' ' + new Date(latest.ts).toLocaleTimeString()
                  : m('waitingStats')
            }}　{{ m('systemUptime') }} {{ frozen?.uptime ?? uptime }}
          </div>
          <div class="cards">
            <template v-if="page === 'overview' || page === 'cpu'">
              <article>
                {{ m('cpuUsage') }}<b>{{ summary.cpu }}</b
                >{{ s.cpu_cores.length }} {{ m('cpuCores') }}
              </article>
              <article>
                {{ m('loadAvg') }}
                <div class="loads">
                  <div v-for="(v, i) in s.load_avg" :key="i">
                    <b>{{ v.toFixed(2) }}</b
                    >{{ [1, 5, 15][i] }} {{ m('mins') }}
                  </div>
                </div>
              </article>
            </template>
            <template v-if="page === 'overview' || page === 'memory'">
              <article>
                {{ m('memory') }}<b>{{ summary.memory }}</b
                >{{ size(s.mem_used * 1024) }} / {{ size(s.mem_total * 1024) }} · {{ m('available') }}
                {{ size(Math.max(0, s.mem_total - s.mem_used) * 1024) }}
              </article>
              <article>
                {{ m('swapMemory')
                }}<b>{{ s.swap_total ? pct((100 * s.swap_used) / s.swap_total) : m('noSwap') }}</b
                >{{ size(s.swap_used * 1024) }} / {{ size(s.swap_total * 1024) }}
              </article>
            </template>
          </div>
          <div class="tools">
            <h3>{{ m('sessionTrend') }}</h3>
            <NButton
              v-for="n in [1, 5, 15]"
              :key="n"
              size="small"
              :class="{ chosen: n === minutes }"
              @click="minutes = n"
              >{{ n }} {{ m('mins') }}</NButton
            >
            <NButton size="small" @click="cleared = Date.now()">{{ m('clearTrend') }}</NButton>
            <NButton size="small" @click="pause">{{ m(frozen ? 'resume' : 'pause') }}</NButton>
          </div>
          <div v-if="page === 'cpu'" class="tools">
            <NButton size="small" :class="{ chosen: !cores }" @click="cores = false">{{
              m('cpuUsage')
            }}</NButton>
            <NButton size="small" :class="{ chosen: cores }" @click="cores = true">{{
              m('cpuCores')
            }}</NButton>
          </div>
          <div v-if="page === 'cpu' && cores" class="cards">
            <article v-for="c in s.cpu_cores" :key="c.core">
              CPU {{ c.core }} · {{ pct(c.percent)
              }}<NProgress type="line" :percentage="c.percent" :show-indicator="false" />
            </article>
          </div>
          <div v-else class="cards plots">
            <article v-for="k in charts" :key="k">
              <strong>{{ k === 'cpu' ? m('cpuUsage') : k === 'network' ? m('networkSpeed') : m(k) }}</strong>
              <div class="value" v-if="k !== 'network'">{{ summary[k] }}</div>
              <div v-else-if="latest" class="rates">
                <span>{{ m('receive') }} {{ speed(latest.rx) }}</span
                ><span>{{ m('transmit') }} {{ speed(latest.tx) }}</span>
              </div>
              <TrendChart
                v-if="points.length"
                :metric="k"
                :points="points"
                :labels="k === 'network' ? [m('receive'), m('transmit')] : [m(k)]"
              />
              <NEmpty v-else :description="m('waitingStats')" />
            </article>
          </div>
          <template v-if="page === 'network'">
            <h3>{{ m('byInterface') }}</h3>
            <article>
              <div v-for="(io, name) in s.net_interfaces" :key="name" class="row">
                <strong>{{ name }}</strong
                ><span>↓ {{ speed(io.receive_kbps) }} · ↑ {{ speed(io.transmit_kbps) }}</span
                ><span
                  >{{ m('total') }} ↓ {{ size(io.receive_bytes) }} / ↑ {{ size(io.transmit_bytes) }}</span
                >
              </div>
            </article>
          </template>
          <slot v-if="page === 'overview'" />
        </template>
        <template v-else>
          <div v-if="page === 'logs'" class="tools">
            <NButton
              v-for="src in sources"
              :key="src"
              size="small"
              :class="{ chosen: source === src }"
              @click="source = src"
              >{{ m('sources.' + src) }}</NButton
            >
            <template v-if="source === 'journal'">
              <NSelect
                v-model:value="period"
                style="width: 145px"
                :options="['hour', 'today', 'boot'].map((value) => ({ value, label: m(value) }))"
              />
              <NSelect
                v-model:value="severity"
                style="width: 170px"
                :options="['all', 'warning', 'error'].map((value) => ({ value, label: m(value) }))"
              />
            </template>
          </div>
          <div class="tools">
            <NInput
              v-model:value="search"
              clearable
              style="flex: 1; min-width: 120px"
              :placeholder="m('filter')"
            />
            <NButton
              v-if="page === 'processes'"
              :class="{ chosen: portsOnly }"
              @click="portsOnly = !portsOnly"
              >{{ m('port') }}</NButton
            >
            <NButton
              v-if="page === 'services'"
              :class="{ chosen: activeOnly }"
              @click="activeOnly = !activeOnly"
              >{{ m('activeOnly') }}</NButton
            >
            <NButton
              v-if="['services', 'logs', 'gpu'].includes(page)"
              :loading="busy"
              :title="m('reload')"
              @click="refresh"
              ><Refresh width="16"
            /></NButton>
          </div>
          <template v-if="page === 'disk'">
            <h3>{{ m('mountPoint') }}</h3>
            <article>
              <div
                v-for="d in s.disk_stats.filter((d) => matches(d.device + ' ' + d.mount_point))"
                :key="d.mount_point"
                class="disk"
              >
                <strong>{{ d.device }} · {{ d.mount_point }}</strong
                >　{{ size(d.used) }} / {{ size(d.total) }} · {{ pct(d.percent) }}
                <NProgress type="line" :percentage="d.percent" :show-indicator="false" color="var(--blue)" />
              </div>
              <NEmpty v-if="!s.disk_stats.some((d) => matches(d.device + ' ' + d.mount_point))" />
            </article>
          </template>
          <template v-else-if="page === 'processes'">
            <div class="meta">{{ m('top30') }}</div>
            <NDataTable size="small" :columns="columns" :data="rows" :scroll-x="950" />
          </template>
          <NEmpty
            v-else-if="busy || failed || !lines.length"
            :description="busy ? m('waitingStats') : failed ? m('unavailable') : m('noRecords')"
          />
          <article v-else-if="page === 'services'">
            <div v-for="unit in services" :key="unit[0]" class="row">
              <strong>{{ unit[0] }}</strong
              ><span>{{ unit[2] }} · {{ unit[3] }}</span
              ><span>{{ unit.slice(4).join(' ') }}</span>
            </div>
            <NEmpty v-if="!services.length" />
          </article>
          <pre v-else>{{ lines.join('\n') }}</pre>
        </template>
      </main>
    </section>
  </div>
</template>
<style scoped>
.dash {
  --blue: #3576b7;
  --line: var(--border-color);
  --muted: var(--text-secondary);
  --surface: var(--bg-secondary);
  background: var(--bg-primary);
  color: var(--text-primary);
  display: flex;
  height: 100%;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  container-type: inline-size;
}
:global([data-theme='dark'] .dash) {
  --blue: #85b9ef;
  --line: #3d444a;
  --muted: #abb1b7;
  --surface: #242729;
  background: #22272d;
  color: #e3e6e9;
}
aside {
  width: clamp(170px, 22%, 212px);
  background: var(--surface);
  border-right: 1px solid var(--line);
  display: flex;
  flex-direction: column;
}
header {
  height: 34px;
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 10px;
  font-weight: 650;
  border-bottom: 1px solid var(--line);
}
nav {
  padding: 7px;
  overflow: auto;
}
nav .n-button {
  justify-content: flex-start;
  padding: 10px 6px;
  height: auto;
  font-weight: 600;
  margin-bottom: 3px;
  color: inherit;
  font-size: 13px;
}
nav :deep(.n-button__content) {
  gap: 9px;
  white-space: normal;
  text-align: left;
  line-height: 16px;
}
aside :deep(svg) {
  color: var(--blue);
  flex: none;
}
small {
  display: block;
  color: var(--muted);
  font-size: 12px;
  margin-top: 4px;
  font-weight: 400;
}
.chosen {
  background: color-mix(in srgb, var(--blue) 18%, transparent);
  color: var(--blue) !important;
}
section {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
}
section header {
  justify-content: center;
}
main {
  overflow: auto;
  padding: 16px;
  flex: 1;
  min-height: 0;
  container-type: inline-size;
}
.meta,
article {
  font-size: 12px;
  color: var(--muted);
}
.meta,
.cards,
.tools,
h3 {
  margin: 0 0 14px;
}
.cards {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(150px, 100%), 1fr));
  gap: 12px;
}
article,
pre {
  min-width: 0;
  border: 1px solid var(--line);
  border-radius: 7px;
  background: var(--surface);
  padding: 16px;
  line-height: 1.75;
  overflow-wrap: anywhere;
  user-select: text;
}
b,
strong,
.value {
  display: block;
  color: var(--text-primary);
  font-weight: 700;
  font-size: 14px;
}
b {
  font-size: 25px;
  line-height: 1.35;
  margin: 10px 0;
}
.loads {
  display: flex;
  gap: 4px;
  justify-content: space-between;
  white-space: nowrap;
  flex-wrap: wrap;
  font-size: 11px;
}
.loads > div {
  flex: 1;
}
.loads b {
  font-size: 16px !important;
  letter-spacing: -0.3px;
}
.cards:not(.plots) article {
  min-height: 112px;
}
.tools .n-button {
  height: 34px;
}
.loads b,
.value {
  font-size: 18px;
}
.tools,
.rates {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
h3 {
  font-size: 16px;
  font-weight: 700;
}
.tools h3 {
  margin: 0 auto 0 0;
}
.plots {
  grid-template-columns: repeat(auto-fit, minmax(min(205px, 100%), 1fr));
}
.plots article {
  padding: 12px;
}
.rates {
  min-height: 32px;
  color: var(--text-primary);
  column-gap: 14px;
}
.rates span:before {
  content: '';
  display: inline-block;
  width: 17px;
  border-top: 2px solid var(--blue);
  vertical-align: middle;
  margin-right: 5px;
}
.rates span + span:before {
  border-top: 2px dashed #eda746;
}
.row {
  display: grid;
  grid-template-columns: 1fr 1fr 1.2fr;
  gap: 12px;
  align-items: center;
  padding: 9px 0;
}
.row strong,
.disk strong {
  font-size: 13px;
}
.disk {
  padding: 14px 0;
}
.row + .row,
.disk + .disk {
  border-top: 1px solid var(--line);
}
pre {
  white-space: pre-wrap;
  background: var(--bg-primary);
  font: 12px/1.9 monospace;
}
@container (max-width:640px) {
  .cards {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .plots,
  .row {
    grid-template-columns: 1fr;
  }
  .row {
    gap: 3px;
  }
}
@container (max-width:370px) {
  .cards {
    grid-template-columns: 1fr;
  }
}
@container (max-width:710px) {
  aside {
    width: 110px;
  }
  small {
    display: none;
  }
}
</style>
