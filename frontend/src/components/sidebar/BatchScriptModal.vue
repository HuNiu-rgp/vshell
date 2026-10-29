<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  NButton,
  NCheckbox,
  NInput,
  NModal,
  NTag,
  useMessage,
} from 'naive-ui'
import { Events } from '@wailsio/runtime'
import IconArrowLeft from '~icons/lucide/arrow-left'
import IconPlay from '~icons/lucide/play'
import IconSearch from '~icons/lucide/search'
import { RunScriptOnConnections } from '../../../bindings/vshell/internal/app/appservice'
import type { Connection, Group } from '../../types'

interface BatchScriptResult {
  connection_id: string
  connection_name: string
  host: string
  output: string
  error?: string
  success: boolean
}

type BatchStatus = 'queued' | 'connecting' | 'running' | 'success' | 'failed'

interface LiveServerState {
  status: BatchStatus
  log: string
  error: string
}

const props = defineProps<{
  show: boolean
  connections: Connection[]
  groups: Group[]
}>()

const emit = defineEmits<{ (event: 'update:show', value: boolean): void }>()
const { t } = useI18n()
const message = useMessage()

const script = ref('')
const search = ref('')
const selectedIDs = ref<string[]>([])
const running = ref(false)
const executionMode = ref(false)
const currentBatchID = ref('')
const liveStates = ref<Record<string, LiveServerState>>({})
const activeLogConnectionID = ref('')
const logContainer = ref<HTMLElement | null>(null)

const visible = computed({
  get: () => props.show,
  set: value => emit('update:show', value),
})
const selectedSet = computed(() => new Set(selectedIDs.value))
const successCount = computed(() =>
  Object.values(liveStates.value).filter(state => state.status === 'success').length,
)
const finishedCount = computed(() =>
  Object.values(liveStates.value).filter(state => state.status === 'success' || state.status === 'failed').length,
)
const allSelected = computed(() =>
  props.connections.length > 0 && selectedIDs.value.length === props.connections.length,
)

const groupNameByID = computed(() =>
  new Map(props.groups.map(group => [group.id, group.name])),
)

const serverSections = computed(() => {
  const query = search.value.trim().toLowerCase()
  const filtered = props.connections.filter(connection => [
    connection.name,
    connection.host,
    connection.username,
    groupNameByID.value.get(connection.group_id || '') || '',
  ].some(value => value.toLowerCase().includes(query)))

  const sections = new Map<string, { key: string; label: string; connections: Connection[] }>()
  for (const connection of filtered) {
    const key = connection.group_id || '__ungrouped__'
    if (!sections.has(key)) {
      sections.set(key, {
        key,
        label: connection.group_id
          ? groupNameByID.value.get(connection.group_id) || t('group.ungrouped')
          : t('group.ungrouped'),
        connections: [],
      })
    }
    sections.get(key)!.connections.push(connection)
  }
  return Array.from(sections.values())
})

const executionServers = computed(() => selectedIDs.value.map(connectionID => {
  const connection = props.connections.find(item => item.id === connectionID)
  return connection ? { connection, state: liveStates.value[connectionID] } : null
}).filter((item): item is { connection: Connection; state: LiveServerState } => item !== null))

const activeExecutionServer = computed(() =>
  executionServers.value.find(item => item.connection.id === activeLogConnectionID.value)
  || executionServers.value[0]
  || null,
)

watch(() => props.show, show => {
  if (!show) return
  script.value = ''
  search.value = ''
  selectedIDs.value = []
  executionMode.value = false
  currentBatchID.value = ''
  liveStates.value = {}
  activeLogConnectionID.value = ''
})

onMounted(() => {
  Events.On('batch-script:progress', handleBatchProgress)
})

onUnmounted(() => {
  Events.Off('batch-script:progress')
})

function timestamp() {
  return new Date().toLocaleTimeString()
}

function appendLog(connectionID: string, text: string) {
  const current = liveStates.value[connectionID]
  if (!current) return
  const maxLogLength = 200_000
  const nextLog = (current.log + text).slice(-maxLogLength)
  liveStates.value = {
    ...liveStates.value,
    [connectionID]: { ...current, log: nextLog },
  }
  if (activeLogConnectionID.value === connectionID) {
    void nextTick(() => {
      if (logContainer.value) logContainer.value.scrollTop = logContainer.value.scrollHeight
    })
  }
}

function setLiveStatus(connectionID: string, status: BatchStatus, error = '') {
  const current = liveStates.value[connectionID]
  if (!current) return
  liveStates.value = {
    ...liveStates.value,
    [connectionID]: { ...current, status, error },
  }
}

function handleBatchProgress(event: any) {
  const data = event?.data
  if (!data || data.batchID !== currentBatchID.value) return
  const connectionID = String(data.connectionID || '')
  if (!liveStates.value[connectionID]) return

  switch (data.status as BatchStatus | 'output') {
    case 'connecting':
      setLiveStatus(connectionID, 'connecting')
      appendLog(connectionID, `[${timestamp()}] ${t('batchScript.logConnecting')}\n`)
      break
    case 'running':
      setLiveStatus(connectionID, 'running')
      appendLog(connectionID, `[${timestamp()}] ${t('batchScript.logRunning')}\n\n`)
      break
    case 'output':
      appendLog(connectionID, String(data.data || ''))
      break
    case 'success':
      setLiveStatus(connectionID, 'success')
      appendLog(connectionID, `\n[${timestamp()}] ${t('batchScript.logSuccess')}\n`)
      break
    case 'failed': {
      const error = String(data.error || t('batchScript.unknownError'))
      setLiveStatus(connectionID, 'failed', error)
      appendLog(connectionID, `\n[${timestamp()}] ${t('batchScript.logFailed', { error })}\n`)
      break
    }
  }
}

function setSelected(connectionID: string, checked: boolean) {
  const next = new Set(selectedIDs.value)
  if (checked) next.add(connectionID)
  else next.delete(connectionID)
  selectedIDs.value = Array.from(next)
}

function toggleAll(checked: boolean) {
  selectedIDs.value = checked ? props.connections.map(connection => connection.id) : []
}

function sectionSelection(sectionIDs: string[]) {
  const selected = sectionIDs.filter(id => selectedSet.value.has(id)).length
  return {
    checked: selected > 0 && selected === sectionIDs.length,
    indeterminate: selected > 0 && selected < sectionIDs.length,
  }
}

function toggleSection(sectionIDs: string[], checked: boolean) {
  const next = new Set(selectedIDs.value)
  for (const id of sectionIDs) {
    if (checked) next.add(id)
    else next.delete(id)
  }
  selectedIDs.value = Array.from(next)
}

async function runScript() {
  if (!script.value.trim()) {
    message.warning(t('batchScript.scriptRequired'))
    return
  }
  if (selectedIDs.value.length === 0) {
    message.warning(t('batchScript.serverRequired'))
    return
  }

  running.value = true
  executionMode.value = true
  currentBatchID.value = crypto.randomUUID()
  activeLogConnectionID.value = selectedIDs.value[0] || ''
  liveStates.value = Object.fromEntries(selectedIDs.value.map(connectionID => [
    connectionID,
    {
      status: 'queued' as BatchStatus,
      log: `[${timestamp()}] ${t('batchScript.logQueued')}\n`,
      error: '',
    },
  ]))
  try {
    const response = await RunScriptOnConnections(currentBatchID.value, selectedIDs.value, script.value)
    for (const result of (response || []) as BatchScriptResult[]) {
      const current = liveStates.value[result.connection_id]
      if (!current) continue
      if (result.output && !current.log.includes(result.output)) {
        appendLog(result.connection_id, result.output)
      }
      if (current.status !== 'success' && current.status !== 'failed') {
        setLiveStatus(result.connection_id, result.success ? 'success' : 'failed', result.error || '')
      }
    }
  } catch (error) {
    message.error(t('batchScript.failedMessage', {
      error: error instanceof Error ? error.message : String(error),
    }))
  } finally {
    running.value = false
  }
}
</script>

<template>
  <NModal
    v-model:show="visible"
    preset="card"
    :title="executionMode ? t('batchScript.liveTitle') : t('batchScript.title')"
    class="batch-script-modal"
    :mask-closable="false"
    :closable="!running"
    :close-on-esc="!running"
    content-style="display: flex; flex: 1; flex-direction: column; min-height: 0; overflow: hidden;"
  >
    <template v-if="!executionMode">
      <div class="batch-editor-layout">
        <section class="batch-script-section">
          <div class="batch-section-title">{{ t('batchScript.script') }}</div>
          <NInput
            v-model:value="script"
            type="textarea"
            :autosize="{ minRows: 14, maxRows: 22 }"
            :placeholder="t('batchScript.scriptPlaceholder')"
          />
        </section>

        <section class="batch-server-section">
          <div class="batch-server-toolbar">
            <div>
              <div class="batch-section-title">{{ t('batchScript.servers') }}</div>
              <div class="batch-selection-count">
                {{ t('batchScript.selectedCount', { selected: selectedIDs.length, total: connections.length }) }}
              </div>
            </div>
            <NCheckbox :checked="allSelected" :indeterminate="selectedIDs.length > 0 && !allSelected" @update:checked="toggleAll">
              {{ t('batchScript.selectAll') }}
            </NCheckbox>
          </div>
          <NInput v-model:value="search" size="small" clearable :placeholder="t('batchScript.searchServers')">
            <template #prefix><IconSearch :width="14" :height="14" /></template>
          </NInput>

          <div class="batch-server-list">
            <div v-for="section in serverSections" :key="section.key" class="batch-server-group">
              <div class="batch-group-heading">
                <NCheckbox
                  :checked="sectionSelection(section.connections.map(connection => connection.id)).checked"
                  :indeterminate="sectionSelection(section.connections.map(connection => connection.id)).indeterminate"
                  @update:checked="(checked: boolean) => toggleSection(section.connections.map(connection => connection.id), checked)"
                >
                  {{ section.label }}
                </NCheckbox>
                <span>{{ section.connections.length }}</span>
              </div>
              <label v-for="connection in section.connections" :key="connection.id" class="batch-server-row">
                <NCheckbox
                  :checked="selectedSet.has(connection.id)"
                  @update:checked="(checked: boolean) => setSelected(connection.id, checked)"
                />
                <span class="batch-server-name">{{ connection.name }}</span>
                <span class="batch-server-host">{{ connection.host }}:{{ connection.port }}</span>
              </label>
            </div>
            <div v-if="serverSections.length === 0" class="batch-empty">
              {{ t('batchScript.noServers') }}
            </div>
          </div>
        </section>
      </div>
    </template>

    <template v-else>
      <div class="batch-live-summary">
        <span>{{ t('batchScript.progress', { finished: finishedCount, total: selectedIDs.length }) }}</span>
        <span>{{ t('batchScript.summary', { success: successCount, total: selectedIDs.length }) }}</span>
      </div>
      <div class="batch-live-layout">
        <div class="batch-live-servers">
          <button
            v-for="item in executionServers"
            :key="item.connection.id"
            class="batch-live-server"
            :class="{ active: activeLogConnectionID === item.connection.id }"
            @click="activeLogConnectionID = item.connection.id"
          >
            <span class="batch-live-server-info">
              <strong>{{ item.connection.name }}</strong>
              <small>{{ item.connection.host }}:{{ item.connection.port }}</small>
            </span>
            <NTag
              size="small"
              :type="item.state.status === 'success' ? 'success' : item.state.status === 'failed' ? 'error' : 'info'"
              :bordered="false"
            >
              {{ t(`batchScript.status.${item.state.status}`) }}
            </NTag>
          </button>
        </div>
        <div class="batch-live-log">
          <div class="batch-live-log-heading">
            <span>{{ activeExecutionServer?.connection.name }}</span>
            <span>{{ activeExecutionServer?.connection.host }}:{{ activeExecutionServer?.connection.port }}</span>
          </div>
          <pre ref="logContainer" class="batch-log-output">{{ activeExecutionServer?.state.log }}</pre>
        </div>
      </div>
    </template>

    <template #footer>
      <div class="batch-footer">
        <NButton v-if="executionMode && !running" @click="executionMode = false">
          <template #icon><IconArrowLeft :width="14" :height="14" /></template>
          {{ t('batchScript.back') }}
        </NButton>
        <span class="batch-footer-spacer" />
        <NButton :disabled="running" @click="visible = false">
          {{ executionMode ? t('common.close') : t('common.cancel') }}
        </NButton>
        <NButton
          v-if="!executionMode"
          type="primary"
          :loading="running"
          :disabled="!script.trim() || selectedIDs.length === 0"
          @click="runScript"
        >
          <template #icon><IconPlay :width="14" :height="14" /></template>
          {{ t('batchScript.run', { count: selectedIDs.length }) }}
        </NButton>
      </div>
    </template>
  </NModal>
</template>

<style>
.batch-script-modal.n-card { width: min(900px, calc(100vw - 48px)); height: min(720px, calc(100vh - 48px)); display: flex; flex-direction: column; }
.batch-script-modal .n-card__content { flex: 1; min-height: 0; overflow: hidden; }
.batch-editor-layout { display: grid; grid-template-columns: minmax(0, 1.15fr) minmax(320px, 0.85fr); height: 100%; min-height: 0; }
.batch-script-section { min-width: 0; padding-right: 18px; }
.batch-server-section { min-width: 0; min-height: 0; padding-left: 18px; display: flex; flex-direction: column; border-left: 1px solid var(--border-color); }
.batch-section-title { color: var(--text-primary); font-size: var(--font-size-base); font-weight: 600; }
.batch-selection-count { margin-top: 2px; color: var(--text-secondary); font-size: 11px; }
.batch-server-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 10px; }
.batch-server-list { flex: 1; min-height: 0; margin-top: 10px; overflow-y: auto; }
.batch-server-group + .batch-server-group { margin-top: 10px; }
.batch-group-heading { display: flex; align-items: center; justify-content: space-between; min-height: 32px; padding: 0 6px; color: var(--text-secondary); background: var(--bg-tertiary); }
.batch-group-heading > span { font-size: 11px; }
.batch-server-row { display: grid; grid-template-columns: 22px minmax(80px, 1fr) minmax(100px, 1fr); align-items: center; gap: 6px; min-height: 34px; padding: 0 6px; cursor: pointer; border-bottom: 1px solid rgba(128, 128, 128, 0.1); }
.batch-server-row:hover { background: var(--hover-overlay); }
.batch-server-name, .batch-server-host { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.batch-server-host { color: var(--text-secondary); font-size: 11px; text-align: right; }
.batch-footer { display: flex; align-items: center; gap: 8px; }
.batch-footer-spacer { flex: 1; }
.batch-live-summary { min-height: 34px; flex-shrink: 0; display: flex; align-items: center; justify-content: space-between; gap: 12px; color: var(--text-secondary); }
.batch-live-layout { flex: 1; min-height: 0; display: grid; grid-template-columns: 280px minmax(0, 1fr); overflow: hidden; border-top: 1px solid var(--border-color); }
.batch-live-servers { min-width: 0; min-height: 0; padding: 8px 8px 8px 0; overflow-y: auto; border-right: 1px solid var(--border-color); }
.batch-live-server { width: 100%; min-height: 48px; padding: 6px 8px; display: flex; align-items: center; justify-content: space-between; gap: 8px; color: var(--text-primary); text-align: left; background: transparent; border: 0; border-radius: 4px; cursor: pointer; }
.batch-live-server:hover, .batch-live-server.active { background: var(--hover-overlay); }
.batch-live-server-info { min-width: 0; display: flex; flex-direction: column; }
.batch-live-server-info strong, .batch-live-server-info small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.batch-live-server-info small { margin-top: 2px; color: var(--text-secondary); font-weight: 400; }
.batch-live-log { min-width: 0; min-height: 0; display: flex; flex-direction: column; overflow: hidden; padding-left: 12px; }
.batch-live-log-heading { min-height: 42px; display: flex; align-items: center; justify-content: space-between; gap: 10px; color: var(--text-secondary); border-bottom: 1px solid var(--border-color); }
.batch-live-log-heading span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.batch-log-output { flex: 1; min-height: 0; max-height: 100%; margin: 0; padding: 12px; overflow: auto; color: var(--text-primary); background: var(--bg-primary); font-family: monospace; font-size: 12px; line-height: 1.5; white-space: pre-wrap; word-break: break-word; }
.batch-empty { padding: 20px 8px; color: var(--text-secondary); text-align: center; }
@media (max-width: 720px) {
  .batch-editor-layout { grid-template-columns: 1fr; }
  .batch-script-section { padding-right: 0; }
  .batch-server-section { margin-top: 16px; padding: 16px 0 0; border-top: 1px solid var(--border-color); border-left: 0; }
  .batch-live-layout { grid-template-columns: 1fr; height: auto; }
  .batch-live-servers { max-height: 190px; border-right: 0; border-bottom: 1px solid var(--border-color); }
  .batch-live-log { height: 320px; padding-left: 0; }
}
</style>
