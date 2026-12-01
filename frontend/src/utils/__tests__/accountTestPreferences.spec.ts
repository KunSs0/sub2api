import { describe, expect, it, vi } from 'vitest'
import {
  getAccountTestPreferences,
  isGrokTestMode,
  isOpenAITestMode,
  saveAccountTestPreferences
} from '../accountTestPreferences'

function installMemoryStorage(seed: Record<string, string> = {}) {
  const values = new Map<string, string>(Object.entries(seed))
  const storage = {
    get length() {
      return values.size
    },
    clear: () => values.clear(),
    getItem: (key: string) => (values.has(key) ? values.get(key)! : null),
    key: (index: number) => Array.from(values.keys())[index] ?? null,
    removeItem: (key: string) => {
      values.delete(key)
    },
    setItem: (key: string, value: string) => {
      values.set(key, String(value))
    }
  } as Storage

  Object.defineProperty(globalThis, 'localStorage', {
    value: storage,
    configurable: true
  })

  return values
}

describe('accountTestPreferences', () => {
  it('没有保存过时返回空偏好', () => {
    installMemoryStorage()
    expect(getAccountTestPreferences(1)).toEqual({})
  })

  it('按账号隔离保存与读取', () => {
    installMemoryStorage()

    saveAccountTestPreferences(1, { modelId: 'claude-sonnet-4-5' })
    saveAccountTestPreferences(2, { modelId: 'gpt-5.4' })

    expect(getAccountTestPreferences(1)).toEqual({ modelId: 'claude-sonnet-4-5' })
    expect(getAccountTestPreferences(2)).toEqual({ modelId: 'gpt-5.4' })
    expect(getAccountTestPreferences(3)).toEqual({})
  })

  it('增量保存不会丢失已有字段', () => {
    installMemoryStorage()

    saveAccountTestPreferences(7, { modelId: 'grok-imagine' })
    saveAccountTestPreferences(7, { grokTestMode: 'image' })

    expect(getAccountTestPreferences(7)).toEqual({
      modelId: 'grok-imagine',
      grokTestMode: 'image'
    })
  })

  it('非法模式与空模型会被丢弃', () => {
    installMemoryStorage({
      'account-test-preferences:9': JSON.stringify({
        modelId: '   ',
        openAITestMode: 'weird',
        grokTestMode: 'audio'
      })
    })

    expect(getAccountTestPreferences(9)).toEqual({})

    saveAccountTestPreferences(9, { modelId: 'gpt-5.4', openAITestMode: 'compact' })
    expect(getAccountTestPreferences(9)).toEqual({ modelId: 'gpt-5.4', openAITestMode: 'compact' })
  })

  it('存储内容损坏时回退为空偏好', () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
    installMemoryStorage({ 'account-test-preferences:5': '{not-json' })

    expect(getAccountTestPreferences(5)).toEqual({})
    expect(warn).toHaveBeenCalled()
    warn.mockRestore()
  })

  it('模式守卫只接受已知取值', () => {
    expect(isOpenAITestMode('compact')).toBe(true)
    expect(isOpenAITestMode('default')).toBe(true)
    expect(isOpenAITestMode('other')).toBe(false)
    expect(isGrokTestMode('realtime')).toBe(true)
    expect(isGrokTestMode('unknown')).toBe(false)
    expect(isGrokTestMode(undefined)).toBe(false)
  })
})
