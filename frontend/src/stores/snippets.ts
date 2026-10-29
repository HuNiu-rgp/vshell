import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  CreateQuickCommand,
  DeleteQuickCommand,
  IncrementQuickCommandRunCount,
  ListQuickCommands,
  UpdateQuickCommand,
} from '../../bindings/vshell/internal/app/appservice'
import type { QuickCommand } from '../types'

export interface SnippetFormData {
  id: string
  name: string
  command: string
  sort_order: number
}

export const useSnippetsStore = defineStore('snippets', () => {
  const snippets = ref<QuickCommand[]>([])
  const loading = ref(false)

  async function loadSnippets() {
    loading.value = true
    try {
      const result = await ListQuickCommands(null)
      snippets.value = (result || []).map((item: any) => ({
        id: item.id || '',
        name: item.name || '',
        command: item.command || '',
        connection_id: item.connection_id || null,
        sort_order: item.sort_order || 0,
        run_count: item.run_count || 0,
      }))
    } finally {
      loading.value = false
    }
  }

  async function createSnippet(data: SnippetFormData) {
    await CreateQuickCommand({
      id: data.id,
      name: data.name,
      command: data.command,
      connection_id: null,
      sort_order: data.sort_order,
    } as any)
    await loadSnippets()
  }

  async function updateSnippet(data: SnippetFormData) {
    await UpdateQuickCommand({
      id: data.id,
      name: data.name,
      command: data.command,
      connection_id: null,
      sort_order: data.sort_order,
    } as any)
    await loadSnippets()
  }

  async function deleteSnippet(id: string) {
    await DeleteQuickCommand(id)
    await loadSnippets()
  }

  async function recordRun(id: string) {
    const snippet = snippets.value.find(item => item.id === id)
    if (!snippet) return
    snippet.run_count += 1
    snippets.value = [...snippets.value].sort((a, b) =>
      b.run_count - a.run_count
      || a.sort_order - b.sort_order
      || a.name.localeCompare(b.name),
    )
    try {
      await IncrementQuickCommandRunCount(id)
    } catch (error) {
      await loadSnippets()
      throw error
    }
  }

  return {
    snippets,
    loading,
    loadSnippets,
    createSnippet,
    updateSnippet,
    deleteSnippet,
    recordRun,
  }
})
