<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import { Events } from '@wailsio/runtime'
import { NButton, NInput, useDialog, useMessage } from 'naive-ui'
import IconBot from '~icons/lucide/bot'
import IconSend from '~icons/lucide/send'
import IconSquare from '~icons/lucide/square'
import IconX from '~icons/lucide/x'
import { GetAIConfig } from '../../../bindings/vshell/internal/app/appservice'
import { useAIChatStore } from '../../stores/aiChat'
import { useLayoutStore } from '../../stores/layout'
import { useTerminalStore } from '../../stores/terminal'
import { useI18n } from 'vue-i18n'

const layout = useLayoutStore()
const terminalStore = useTerminalStore()
const chatStore = useAIChatStore()
const message = useMessage()
const dialog = useDialog()
const { t } = useI18n()
const messageList = ref<HTMLElement | null>(null)
const configured = ref<boolean | null>(null)

const activeShellTab = computed(() => {
  const tab = terminalStore.tabs.find(item => item.id === terminalStore.activeTabID)
  return tab && tab.type !== 'editor' ? tab : null
})
const activeTabID = computed(() => activeShellTab.value?.id || '')
const chatID = computed(() => activeShellTab.value?.connectionID || activeTabID.value)
const session = computed(() => {
  if (!chatID.value) return null
  if (activeShellTab.value?.connectionID) chatStore.adoptSession(activeTabID.value, chatID.value)
  return chatStore.getSession(chatID.value)
})
const draft = computed({
  get: () => session.value?.draft || '',
  set: value => {
    if (session.value) {
      session.value.draft = value
      chatStore.persist()
    }
  },
})

function isAIConfigured(config: Awaited<ReturnType<typeof GetAIConfig>>) {
  return config.auth_mode === 'chatgpt'
    ? config.chatgpt_connected && config.chatgpt_plan_enabled
    : config.api_key_set
}

function renderMarkdown(content: string) {
  const rendered = marked.parse(content, { gfm: true, breaks: true, async: false }) as string
  const sanitized = DOMPurify.sanitize(rendered)
  const document = new DOMParser().parseFromString(sanitized, 'text/html')
  document.querySelectorAll('pre > code').forEach((code) => {
    const language = Array.from(code.classList).find(name => name.startsWith('language-'))?.slice(9)
    if (!['sh', 'shell', 'bash', 'zsh'].includes(language || '')) return
    const command = code.textContent?.trim()
    if (!command) return
    const button = document.createElement('button')
    button.type = 'button'
    button.className = 'ai-run-command'
    button.dataset.command = encodeURIComponent(command)
    button.textContent = t('ai.runCommand')
    code.parentElement?.prepend(button)
  })
  return document.body.innerHTML
}

function handleMessageClick(event: MouseEvent) {
  const target = (event.target as HTMLElement).closest<HTMLButtonElement>('.ai-run-command')
  const tab = activeShellTab.value
  if (!target?.dataset.command || !tab) return
  const command = decodeURIComponent(target.dataset.command)
  dialog.warning({
    title: t('ai.runCommandTitle'),
    content: `${t('ai.runCommandConfirm')}\n\n${command}`,
    positiveText: t('ai.runCommand'),
    negativeText: t('common.cancel'),
    onPositiveClick: () => {
      Events.Emit('terminal:stdin', {
        sessionID: tab.id,
        data: command.endsWith('\n') ? command : `${command}\r`,
      })
      message.success(t('ai.commandSent'))
    },
  })
}

async function scrollToBottom() {
  await nextTick()
  if (messageList.value) messageList.value.scrollTop = messageList.value.scrollHeight
}

async function send() {
  const tabID = chatID.value
  const content = draft.value.trim()
  if (!tabID || !content || session.value?.sending) return
  if (!configured.value) {
    try {
      configured.value = isAIConfigured(await GetAIConfig())
    } catch {
      configured.value = false
    }
    if (!configured.value) {
      message.warning(t('ai.configureFirst'))
      return
    }
  }

  void chatStore.send(tabID, content)
    .catch((error: unknown) => message.error(t('ai.requestFailed', { error: String(error) })))
  await scrollToBottom()
}

function handleKeydown(event: KeyboardEvent) {
  if (event.key === 'Enter' && !event.shiftKey) {
    event.preventDefault()
    void send()
  }
}

watch(
  () => [activeTabID.value, session.value?.messages.map(item => item.content).join('\u0000')],
  () => { void scrollToBottom() },
)

onMounted(async () => {
  try {
    configured.value = isAIConfigured(await GetAIConfig())
  } catch {
    configured.value = false
  }
  await scrollToBottom()
})
</script>

<template>
  <section class="ai-panel">
    <header class="ai-header">
      <div class="ai-title">
        <IconBot :width="17" :height="17" />
        <span>{{ t('ai.title') }}</span>
        <span v-if="activeShellTab" class="ai-tab-name">· {{ activeShellTab.title }}</span>
      </div>
      <div class="flex items-center gap-1">
        <NButton quaternary size="tiny" :title="t('common.close')" @click="layout.toggleAIChat()"><IconX :width="16" /></NButton>
      </div>
    </header>

    <div ref="messageList" class="ai-messages" @click="handleMessageClick">
      <div v-if="!activeShellTab" class="ai-empty">
        <IconBot :width="34" :height="34" />
        <strong>{{ t('ai.noShellTitle') }}</strong>
        <span>{{ t('ai.noShellHint') }}</span>
      </div>
      <div v-else-if="!session?.messages.length" class="ai-empty">
        <IconBot :width="34" :height="34" />
        <strong>{{ t('ai.emptyTitle') }}</strong>
        <span>{{ configured === false ? t('ai.configureHint') : t('ai.emptyHint') }}</span>
      </div>
      <div v-for="(item, index) in session?.messages || []" :key="index" class="ai-message" :class="`ai-message--${item.role}`">
        <div class="ai-role">{{ item.role === 'user' ? t('ai.you') : 'OpenAI' }}</div>
        <div v-if="item.role === 'assistant'" class="ai-content ai-markdown" v-html="renderMarkdown(item.content || '···')"></div>
        <div v-else class="ai-content">{{ item.content }}</div>
      </div>
    </div>

    <footer class="ai-composer">
      <NInput
        v-model:value="draft"
        type="textarea"
        :autosize="{ minRows: 2, maxRows: 6 }"
        :placeholder="activeShellTab ? t('ai.placeholder') : t('ai.noShellPlaceholder')"
        :disabled="!activeShellTab || session?.sending"
        @keydown="handleKeydown"
      />
      <NButton v-if="session?.sending" type="warning" class="ai-send" :title="t('ai.stop')" @click="chatStore.stop(chatID)">
        <IconSquare :width="15" />
      </NButton>
      <NButton v-else type="primary" class="ai-send" :disabled="!activeShellTab || !draft.trim()" :title="t('ai.send')" @click="send">
        <IconSend :width="16" />
      </NButton>
    </footer>
  </section>
</template>

<style scoped>
.ai-panel { height: 100%; display: flex; flex-direction: column; min-width: 0; background: var(--bg-secondary); border-radius: var(--border-radius); overflow: hidden; }
.ai-header { height: 40px; flex: 0 0 auto; display: flex; align-items: center; justify-content: space-between; padding: 0 8px 0 12px; border-bottom: 1px solid var(--border-color); }
.ai-title { display: flex; min-width: 0; align-items: center; gap: 7px; color: var(--text-primary); font-weight: 600; }
.ai-tab-name { min-width: 0; overflow: hidden; color: var(--text-secondary); font-size: 12px; font-weight: 400; text-overflow: ellipsis; white-space: nowrap; }
.ai-messages { flex: 1; min-height: 0; overflow-y: auto; padding: 14px; }
.ai-empty { height: 100%; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 9px; color: var(--text-secondary); text-align: center; }
.ai-empty strong { color: var(--text-primary); font-size: 15px; }
.ai-empty span { max-width: 260px; line-height: 1.5; }
.ai-message { margin-bottom: 16px; }
.ai-message--user { margin-left: 32px; }
.ai-role { margin-bottom: 5px; color: var(--text-secondary); font-size: 11px; font-weight: 600; }
.ai-message--user .ai-role { text-align: right; }
.ai-content { padding: 10px 12px; border: 1px solid var(--border-color); border-radius: 8px; background: var(--bg-tertiary); color: var(--text-primary); line-height: 1.55; white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
.ai-message--user .ai-content { background: color-mix(in srgb, var(--color-primary) 16%, var(--bg-tertiary)); border-color: color-mix(in srgb, var(--color-primary) 45%, var(--border-color)); }
.ai-markdown { white-space: normal; }
.ai-markdown :deep(> :first-child) { margin-top: 0; }
.ai-markdown :deep(> :last-child) { margin-bottom: 0; }
.ai-markdown :deep(p), .ai-markdown :deep(ul), .ai-markdown :deep(ol), .ai-markdown :deep(pre), .ai-markdown :deep(blockquote) { margin: 0 0 10px; }
.ai-markdown :deep(ul), .ai-markdown :deep(ol) { padding-left: 22px; }
.ai-markdown :deep(li + li) { margin-top: 4px; }
.ai-markdown :deep(code) { padding: 2px 5px; border-radius: 4px; background: color-mix(in srgb, var(--bg-primary) 70%, transparent); font-family: var(--terminal-font-family, Menlo, monospace); font-size: 0.92em; }
.ai-markdown :deep(pre) { overflow-x: auto; padding: 10px 12px; border: 1px solid var(--border-color); border-radius: 6px; background: var(--bg-primary); }
.ai-markdown :deep(pre:has(.ai-run-command)) { position: relative; padding-top: 36px; }
.ai-markdown :deep(.ai-run-command) { position: absolute; top: 6px; right: 7px; padding: 3px 8px; border: 1px solid var(--border-color); border-radius: 5px; background: var(--bg-tertiary); color: var(--color-primary); cursor: pointer; font-size: 11px; }
.ai-markdown :deep(.ai-run-command:hover) { border-color: var(--color-primary); }
.ai-markdown :deep(pre code) { padding: 0; background: transparent; white-space: pre; }
.ai-markdown :deep(blockquote) { padding-left: 10px; border-left: 3px solid var(--color-primary); color: var(--text-secondary); }
.ai-markdown :deep(a) { color: var(--color-primary); text-decoration: none; }
.ai-markdown :deep(a:hover) { text-decoration: underline; }
.ai-markdown :deep(h1), .ai-markdown :deep(h2), .ai-markdown :deep(h3), .ai-markdown :deep(h4) { margin: 14px 0 8px; line-height: 1.3; }
.ai-markdown :deep(h1) { font-size: 18px; }
.ai-markdown :deep(h2) { font-size: 16px; }
.ai-markdown :deep(h3), .ai-markdown :deep(h4) { font-size: 14px; }
.ai-composer { flex: 0 0 auto; display: flex; align-items: flex-end; gap: 7px; padding: 10px; border-top: 1px solid var(--border-color); }
.ai-send { width: 36px; height: 34px; padding: 0; flex: 0 0 auto; }
</style>
