<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { NButton, NInput, NModal, useDialog, useMessage } from 'naive-ui'
import { h } from 'vue'
import { Events } from '@wailsio/runtime'
import IconBraces from '~icons/lucide/braces'
import { useSnippetsStore } from '../../stores/snippets'
import { useSettingsStore } from '../../stores/settings'
import { shortcutActionFromKeyboardEvent } from '../../composables/useShortcuts'
import { useI18n } from 'vue-i18n'
import IconSearch from '~icons/lucide/search'
import IconServer from '~icons/lucide/server'
import { useConnectionStore } from '../../stores/connection'
import { useTerminalStore } from '../../stores/terminal'
import { useTerminalManager } from '../../composables/useTerminalManager'

const { t } = useI18n()
const connections = useConnectionStore()
const terminal = useTerminalStore()
const { focusTerminal } = useTerminalManager()
const message = useMessage()
const dialog = useDialog()
const snippets = useSnippetsStore()
const settings = useSettingsStore()
const scripts = ref(false)
const labels = computed(() => scripts.value ? 'snippets.quick' : 'connection.quickConnect')
const show = ref(false)
const query = ref('')
const selected = ref(0)
const input = ref<InstanceType<typeof NInput> | null>(null)
const list = ref<HTMLElement | null>(null)
const matches = computed(() => {
  const term = query.value.trim().toLowerCase()
  if (scripts.value) {
    return snippets.snippets.filter(item => [item.name, item.command].some(s => s.toLowerCase().includes(term)))
      .map(item => ({ id: item.id, name: item.name, detail: item.command.replace(/\s+/g, ' ').trim() }))
  }
  return connections.connections.filter(conn =>
    [conn.name, conn.host].some(value => value?.toLowerCase().includes(term)))
    .map(conn => ({ id: conn.id, name: conn.name || conn.host, detail: `${conn.host.includes(':') ? '[' + conn.host + ']' : conn.host}:${conn.port}` }))
})

watch(query, () => { selected.value = 0; if (list.value) list.value.scrollTop = 0 })

function openShortcut(e: KeyboardEvent) {
  if (e.isComposing || document.documentElement.hasAttribute('data-shortcut-capturing')) return
  const action = shortcutActionFromKeyboardEvent(settings.shortcuts, e)
  if (action !== 'quickConnect' && action !== 'quickScript') return
  e.preventDefault()
  e.stopPropagation()
  if (e.repeat || show.value || (action === 'quickConnect' && connections.connecting)) return
  scripts.value = action === 'quickScript'
  query.value = ''
  selected.value = 0
  show.value = true
  if (scripts.value) {
    void snippets.loadSnippets().catch(error => message.error(t('snippets.loadFailed', { error: String(error) })))
  } else void connections.loadConnections()
}

function choose(id: string) {
  if (!show.value) return
  if (!scripts.value) return connect(id)
  const script = snippets.snippets.find(item => item.id === id)
  if (!script || snippets.loading) return
  const tab = terminal.tabs.find(item => item.id === terminal.activeTabID)
  const ready = () => tab && tab.type !== 'editor' && tab.connected === true && terminal.activeTabID === tab.id && terminal.tabs.includes(tab)
  show.value = false
  dialog.info({
    title: script.name,
    content: () => h('div', [
      h('strong', ready() ? t('snippets.target', { name: tab?.title }) : t('snippets.noTerminal')),
      h('pre', { style: 'white-space:pre-wrap;overflow-wrap:anywhere;max-height:45vh;overflow:auto;user-select:text' }, script.command),
    ]),
    negativeText: t('common.close'),
    positiveText: ready() ? t('snippets.run') : undefined,
    onPositiveClick: () => {
      if (!tab || !ready()) { message.warning(t('snippets.noTerminal')); return }
      Events.Emit('terminal:stdin', { sessionID: tab.id, data: script.command.endsWith('\n') ? script.command : script.command + '\r' })
      void snippets.recordRun(id).catch(error => console.error('Failed to record snippet run:', error))
    },
  })
}

async function connect(id: string) {
  const conn = connections.connections.find(item => item.id === id)
  if (!conn || connections.connecting) return
  show.value = false
  try {
    const sessionID = await connections.connect(id)
    terminal.addTab({ id: sessionID, connectionID: id, title: conn.name || conn.host, connected: true })
    await nextTick()
    requestAnimationFrame(() => focusTerminal(sessionID))
  } catch (error) {
    message.error(`${t('connection.connectFailed')}: ${String(error)}`)
  }
}

function navigate(e: KeyboardEvent) {
  if (e.isComposing || !matches.value.length) return
  if (e.key === 'Enter') {
    const conn = matches.value[selected.value]
    if (conn) { e.preventDefault(); void choose(conn.id) }
  } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    selected.value = Math.max(0, Math.min(matches.value.length - 1, selected.value + (e.key === 'ArrowDown' ? 1 : -1)))
    list.value?.children[selected.value]?.scrollIntoView({ block: 'nearest' })
  }
}

onMounted(() => window.addEventListener('keydown', openShortcut, true))
onUnmounted(() => window.removeEventListener('keydown', openShortcut, true))
</script>

<template>
  <NModal v-model:show="show" preset="card" :title="t(labels)" style="width: min(580px, 92vw)" @after-enter="input?.focus()">
    <NInput ref="input" v-model:value="query" clearable :placeholder="t(labels + 'Search')" @keydown="navigate">
      <template #prefix><IconSearch :width="16" :height="16" /></template>
    </NInput>
    <div ref="list" class="quick-results">
      <NButton v-for="(conn, index) in matches" :key="conn.id" block quaternary
        class="quick-row" :class="{ 'quick-selected': selected === index }"
        @focus="selected = index" @click="choose(conn.id)">
        <span class="quick-item">
          <component :is="scripts ? IconBraces : IconServer" class="quick-icon" :width="16" :height="16" />
          <span class="quick-name" :title="conn.name">{{ conn.name }}</span>
          <span class="quick-address" :title="conn.detail">{{ conn.detail }}</span>
        </span>
      </NButton>
      <div v-if="!matches.length" class="quick-empty">{{ t(labels + 'Empty') }}</div>
    </div>
    <div class="quick-footer">
      <span>{{ t(labels + 'Count', { count: matches.length }) }}</span>
      <span>{{ t(labels + 'Keys') }}</span>
    </div>
  </NModal>
</template>

<style scoped>
.quick-results { margin-top: 10px; max-height: min(40vh, 360px); overflow-y: auto; }
.quick-row { height: 40px; margin-block: 2px; padding-inline: 9px; }
.quick-row :deep(.n-button__content) { width: 100%; min-width: 0; }
.quick-selected { background: color-mix(in srgb, var(--color-primary) 13%, transparent); box-shadow: inset 2px 0 var(--color-primary); }
.quick-item { display: grid; width: 100%; grid-template-columns: auto minmax(0, 1fr) minmax(0, auto); align-items: center; gap: 9px; text-align: left; }
.quick-name, .quick-address { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.quick-name { color: var(--text-primary); font-weight: 550; }
.quick-icon, .quick-address, .quick-footer, .quick-empty { color: var(--text-secondary); }
.quick-address { max-width: min(36vw, 205px); font-family: monospace; font-size: 12px; }
.quick-empty { padding-block: 24px; text-align: center; }
.quick-footer { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 4px 12px; padding-top: 10px; margin-top: 8px; border-top: 1px solid var(--border-color); font-size: 12px; }
</style>
