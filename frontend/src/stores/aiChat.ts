import { defineStore } from 'pinia'
import { ref } from 'vue'
import { Events } from '@wailsio/runtime'
import { CancelAIChat, StartAIChat } from '../../bindings/vshell/internal/app/appservice'

const storageKey = 'vshell:ai-chat-sessions:v1'

export interface AIChatMessage {
  role: 'user' | 'assistant'
  content: string
}

export interface AIChatSession {
  messages: AIChatMessage[]
  draft: string
  sending: boolean
  requestID: string
}

function createSession(): AIChatSession {
  return { messages: [], draft: '', sending: false, requestID: '' }
}

function newRequestID() {
  return globalThis.crypto?.randomUUID?.() || `${Date.now()}-${Math.random().toString(36).slice(2)}`
}

export const useAIChatStore = defineStore('ai-chat', () => {
  const sessions = ref<Record<string, AIChatSession>>(loadSessions())
  const requestChunks = new Map<string, Map<number, string>>()
  const requestSessions = new Map<string, AIChatSession>()

  function persist() {
    const saved = Object.fromEntries(Object.entries(sessions.value).map(([id, session]) => [id, {
      messages: session.messages,
      draft: session.draft,
      sending: false,
      requestID: '',
    }]))
    localStorage.setItem(storageKey, JSON.stringify(saved))
  }

  function getSession(tabID: string): AIChatSession {
    if (!sessions.value[tabID]) {
      sessions.value[tabID] = createSession()
      persist()
    }
    return sessions.value[tabID]
  }

  function findByRequestID(requestID: string): AIChatSession | undefined {
    return requestSessions.get(requestID)
      || Object.values(sessions.value).find(session => session.requestID === requestID)
  }

  async function send(tabID: string, content: string) {
    const session = getSession(tabID)
    const text = content.trim()
    if (!text || session.sending) return

    session.messages.push({ role: 'user', content: text })
    session.messages.push({ role: 'assistant', content: '' })
    session.draft = ''
    session.sending = true
    session.requestID = newRequestID()
    requestChunks.set(session.requestID, new Map())
    requestSessions.set(session.requestID, session)
    persist()
    const activeRequestID = session.requestID
    const history = session.messages
      .slice(0, -1)
      .map(item => ({ role: item.role, content: item.content }))

    try {
      await StartAIChat(activeRequestID, history)
    } catch (error) {
      const assistant = session.messages[session.messages.length - 1]
      if (assistant?.role === 'assistant' && !assistant.content) session.messages.pop()
      throw error
    } finally {
      if (session.requestID === activeRequestID) {
        session.sending = false
        session.requestID = ''
        persist()
      }
    }
  }

  function stop(tabID: string) {
    const session = sessions.value[tabID]
    if (session?.requestID) CancelAIChat(session.requestID)
  }

  function clear(tabID: string) {
    const session = sessions.value[tabID]
    if (!session) return
    stop(tabID)
    session.messages = []
    session.draft = ''
    persist()
  }

  function removeSession(tabID: string) {
    const session = sessions.value[tabID]
    if (session?.requestID) CancelAIChat(session.requestID)
    delete sessions.value[tabID]
    persist()
  }

  function adoptSession(tabID: string, connectionID: string) {
    if (!connectionID || tabID === connectionID || sessions.value[connectionID] || !sessions.value[tabID]) return
    sessions.value[connectionID] = sessions.value[tabID]
    delete sessions.value[tabID]
    persist()
  }

  Events.On('ai:delta', (event: any) => {
    const requestID = event.data?.requestID
    if (!requestID) return
    const session = findByRequestID(requestID)
    const assistant = session?.messages[session.messages.length - 1]
    if (assistant?.role === 'assistant') {
      const chunks = requestChunks.get(requestID) || new Map<number, string>()
      requestChunks.set(requestID, chunks)
      chunks.set(Number(event.data.sequence), event.data.delta || '')
      assistant.content = [...chunks.entries()]
        .sort(([left], [right]) => left - right)
        .map(([, delta]) => delta)
        .join('')
      persist()
    }
  })
  Events.On('ai:done', (event: any) => {
    const session = findByRequestID(event.data?.requestID)
    if (session) {
      session.sending = false
      persist()
    }
  })
  Events.On('ai:cancelled', (event: any) => {
    const session = findByRequestID(event.data?.requestID)
    if (session) {
      session.sending = false
      persist()
    }
  })

  return { sessions, getSession, send, stop, clear, removeSession, adoptSession, persist }
})

function loadSessions(): Record<string, AIChatSession> {
  try {
    const saved = JSON.parse(localStorage.getItem(storageKey) || '{}') as Record<string, AIChatSession>
    for (const session of Object.values(saved)) {
      session.sending = false
      session.requestID = ''
    }
    return saved
  } catch {
    return {}
  }
}
