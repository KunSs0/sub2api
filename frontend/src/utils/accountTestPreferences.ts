/**
 * 账号测试弹窗的本地偏好：按账号记住上次测试选中的模型 / 测试模式。
 *
 * 不同渠道（platform）可用的模型不同，因此必须按 account.id 分开存储，
 * 而不是全局只存一个模型。
 */

const STORAGE_KEY_PREFIX = 'account-test-preferences:'

export type OpenAITestMode = 'default' | 'compact'

export type GrokTestMode = 'text' | 'image' | 'video' | 'search' | 'tts' | 'stt' | 'realtime'

export const OPENAI_TEST_MODES: readonly OpenAITestMode[] = ['default', 'compact']

export const GROK_TEST_MODES: readonly GrokTestMode[] = [
  'text',
  'image',
  'video',
  'search',
  'tts',
  'stt',
  'realtime'
]

export interface AccountTestPreferences {
  modelId?: string
  openAITestMode?: OpenAITestMode
  grokTestMode?: GrokTestMode
}

export function isOpenAITestMode(value: unknown): value is OpenAITestMode {
  return typeof value === 'string' && (OPENAI_TEST_MODES as readonly string[]).includes(value)
}

export function isGrokTestMode(value: unknown): value is GrokTestMode {
  return typeof value === 'string' && (GROK_TEST_MODES as readonly string[]).includes(value)
}

const getStorage = (): Storage | null => {
  try {
    if (typeof localStorage === 'undefined') return null
    return localStorage
  } catch {
    return null
  }
}

const storageKey = (accountId: number | string) => `${STORAGE_KEY_PREFIX}${accountId}`

const hasAccountId = (accountId: number | string | null | undefined): accountId is number | string =>
  accountId !== null && accountId !== undefined && String(accountId).trim() !== ''

const sanitizePreferences = (raw: unknown): AccountTestPreferences => {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {}

  const record = raw as Record<string, unknown>
  const preferences: AccountTestPreferences = {}

  if (typeof record.modelId === 'string' && record.modelId.trim()) {
    preferences.modelId = record.modelId.trim()
  }
  if (isOpenAITestMode(record.openAITestMode)) {
    preferences.openAITestMode = record.openAITestMode
  }
  if (isGrokTestMode(record.grokTestMode)) {
    preferences.grokTestMode = record.grokTestMode
  }

  return preferences
}

export function getAccountTestPreferences(
  accountId: number | string | null | undefined
): AccountTestPreferences {
  if (!hasAccountId(accountId)) return {}

  const storage = getStorage()
  if (!storage) return {}

  try {
    const raw = storage.getItem(storageKey(accountId))
    if (!raw) return {}
    return sanitizePreferences(JSON.parse(raw))
  } catch (error) {
    console.warn('Failed to read account test preferences:', error)
    return {}
  }
}

export function saveAccountTestPreferences(
  accountId: number | string | null | undefined,
  patch: AccountTestPreferences
): void {
  if (!hasAccountId(accountId)) return

  const storage = getStorage()
  if (!storage) return

  const next: AccountTestPreferences = {
    ...getAccountTestPreferences(accountId),
    ...sanitizePreferences(patch)
  }

  try {
    storage.setItem(storageKey(accountId), JSON.stringify(next))
  } catch (error) {
    console.warn('Failed to persist account test preferences:', error)
  }
}
