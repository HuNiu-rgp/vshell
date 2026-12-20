<script setup lang="ts">
import { useLayoutStore } from '../../stores/layout'
import IconServer from '~icons/lucide/server'
import IconBraces from '~icons/lucide/braces'
import IconNetwork from '~icons/lucide/network'
import IconKeyRound from '~icons/lucide/key-round'
import IconFileText from '~icons/lucide/file-text'
import IconActivity from '~icons/lucide/activity'
import IconFolder from '~icons/lucide/folder'
import IconArrowLeftRight from '~icons/lucide/arrow-left-right'
import IconSettings from '~icons/lucide/settings'
import IconBot from '~icons/lucide/bot'
import type { SidebarView } from '../../stores/layout'

defineProps<{
  macTitlebar?: boolean
}>()

const emit = defineEmits<{
  (e: 'openSettings'): void
  (e: 'showSidebar'): void
  (e: 'toggleSidebar'): void
}>()
const layout = useLayoutStore()

function selectSidebar(view: SidebarView) {
  if (layout.activeSidebar === view) {
    emit('toggleSidebar')
    return
  }

  layout.setSidebar(view)
  emit('showSidebar')
}
</script>

<template>
  <div
    class="h-10 shrink-0 flex items-center bg-[var(--bg-tertiary)] px-1 thin-border-b relative overflow-hidden"
    style="-webkit-app-region: drag"
  >
    <div
      class="flex items-center gap-[2px] h-full"
      :class="{ 'pl-[72px]': macTitlebar }"
      style="-webkit-app-region: no-drag"
    >
      <button
        class="w-9 h-8 flex-center bg-transparent border-none rounded-[var(--border-radius)] cursor-pointer text-[var(--text-secondary)] relative transition-colors duration-150 hover:text-[var(--text-primary)] hover:bg-[var(--hover-overlay)]"
        :class="{ '!text-[var(--color-primary)]': layout.activeSidebar === 'connections' }"
        @click="selectSidebar('connections')"
        title="Connections"
      >
        <IconServer :width="19" :height="19" />
        <span v-if="layout.activeSidebar === 'connections'" class="absolute left-2 right-2 bottom-0 h-[2px] bg-[var(--color-primary)] rounded-t-[2px]" />
      </button>
      <button
        class="w-9 h-8 flex-center bg-transparent border-none rounded-[var(--border-radius)] cursor-pointer text-[var(--text-secondary)] relative transition-colors duration-150 hover:text-[var(--text-primary)] hover:bg-[var(--hover-overlay)]"
        :class="{ '!text-[var(--color-primary)]': layout.activeSidebar === 'snippets' }"
        @click="selectSidebar('snippets')"
        title="Snippets"
      >
        <IconBraces :width="19" :height="19" />
        <span v-if="layout.activeSidebar === 'snippets'" class="absolute left-2 right-2 bottom-0 h-[2px] bg-[var(--color-primary)] rounded-t-[2px]" />
      </button>
      <button
        class="w-9 h-8 flex-center bg-transparent border-none rounded-[var(--border-radius)] cursor-pointer text-[var(--text-secondary)] relative transition-colors duration-150 hover:text-[var(--text-primary)] hover:bg-[var(--hover-overlay)]"
        :class="{ '!text-[var(--color-primary)]': layout.activeSidebar === 'proxies' }"
        @click="selectSidebar('proxies')"
        title="Proxies"
      >
        <IconNetwork :width="19" :height="19" />
        <span v-if="layout.activeSidebar === 'proxies'" class="absolute left-2 right-2 bottom-0 h-[2px] bg-[var(--color-primary)] rounded-t-[2px]" />
      </button>
      <button
        class="w-9 h-8 flex-center bg-transparent border-none rounded-[var(--border-radius)] cursor-pointer text-[var(--text-secondary)] relative transition-colors duration-150 hover:text-[var(--text-primary)] hover:bg-[var(--hover-overlay)]"
        :class="{ '!text-[var(--color-primary)]': layout.activeSidebar === 'keys' }"
        @click="selectSidebar('keys')"
        title="SSH Keys"
      >
        <IconKeyRound :width="19" :height="19" />
        <span v-if="layout.activeSidebar === 'keys'" class="absolute left-2 right-2 bottom-0 h-[2px] bg-[var(--color-primary)] rounded-t-[2px]" />
      </button>
      <button
        class="w-9 h-8 flex-center bg-transparent border-none rounded-[var(--border-radius)] cursor-pointer text-[var(--text-secondary)] relative transition-colors duration-150 hover:text-[var(--text-primary)] hover:bg-[var(--hover-overlay)]"
        :class="{ '!text-[var(--color-primary)]': layout.activeSidebar === 'ssh-config' }"
        @click="selectSidebar('ssh-config')"
        title="SSH Config"
      >
        <IconFileText :width="19" :height="19" />
        <span v-if="layout.activeSidebar === 'ssh-config'" class="absolute left-2 right-2 bottom-0 h-[2px] bg-[var(--color-primary)] rounded-t-[2px]" />
      </button>
      <button
        class="w-9 h-8 flex-center bg-transparent border-none rounded-[var(--border-radius)] cursor-pointer text-[var(--text-secondary)] relative transition-colors duration-150 hover:text-[var(--text-primary)] hover:bg-[var(--hover-overlay)]"
        :class="{ '!text-[var(--color-primary)]': layout.activeSidebar === 'port-forward' }"
        @click="selectSidebar('port-forward')"
        title="Port Forwards"
      >
        <IconArrowLeftRight :width="19" :height="19" />
        <span v-if="layout.activeSidebar === 'port-forward'" class="absolute left-2 right-2 bottom-0 h-[2px] bg-[var(--color-primary)] rounded-t-[2px]" />
      </button>
    </div>

    <div class="absolute inset-0 flex items-center justify-center pointer-events-none">
      <slot name="title" />
    </div>

    <div class="flex-1" />

    <div class="flex items-center gap-[2px] h-full" style="-webkit-app-region: no-drag">
      <button
        class="w-9 h-8 flex-center bg-transparent border-none rounded-[var(--border-radius)] cursor-pointer text-[var(--text-secondary)] relative transition-colors duration-150 hover:text-[var(--text-primary)] hover:bg-[var(--hover-overlay)]"
        :class="{ '!text-[var(--color-primary)]': layout.aiChatVisible }"
        @click="layout.toggleAIChat()"
        title="AI Assistant"
      >
        <IconBot :width="19" :height="19" />
        <span v-if="layout.aiChatVisible" class="absolute left-2 right-2 bottom-0 h-[2px] bg-[var(--color-primary)] rounded-t-[2px]" />
      </button>
      <button
        class="w-9 h-8 flex-center bg-transparent border-none rounded-[var(--border-radius)] cursor-pointer text-[var(--text-secondary)] relative transition-colors duration-150 hover:text-[var(--text-primary)] hover:bg-[var(--hover-overlay)]"
        :class="{ '!text-[var(--color-primary)]': layout.activeBottomTool === 'sftp' }"
        @click="layout.toggleBottomTool('sftp')"
        title="SFTP"
      >
        <IconFolder :width="19" :height="19" />
      </button>
      <button
        class="w-9 h-8 flex-center bg-transparent border-none rounded-[var(--border-radius)] cursor-pointer text-[var(--text-secondary)] relative transition-colors duration-150 hover:text-[var(--text-primary)] hover:bg-[var(--hover-overlay)]"
        :class="{ '!text-[var(--color-primary)]': layout.activeBottomTool === 'monitor' }"
        @click="layout.toggleBottomTool('monitor')"
        title="Monitor"
      >
        <IconActivity :width="19" :height="19" />
      </button>
      <button
        class="w-9 h-8 flex-center bg-transparent border-none rounded-[var(--border-radius)] cursor-pointer text-[var(--text-secondary)] transition-colors duration-150 hover:text-[var(--text-primary)] hover:bg-[var(--hover-overlay)]"
        @click="emit('openSettings')"
        title="Settings"
      >
        <IconSettings :width="19" :height="19" />
      </button>
      <slot name="window-actions" />
    </div>

    <slot />
  </div>
</template>
