import { ref } from 'vue'
import { fetchClaudePoolAccess } from '@/api/claudePool'

// 号池可见性是「按用户」的，不能塞进公共设置，登录后单独取一次并缓存。
const visible = ref(false)
const loaded = ref(false)
let pending: Promise<boolean> | null = null

/** 取一次可见性（并发调用合并为一次请求）。 */
export function ensureClaudePoolAccess(force = false): Promise<boolean> {
  if (loaded.value && !force) return Promise.resolve(visible.value)
  if (pending) return pending
  pending = fetchClaudePoolAccess()
    .then((res) => {
      visible.value = res?.visible === true
      loaded.value = true
      return visible.value
    })
    .catch(() => {
      visible.value = false
      loaded.value = true
      return false
    })
    .finally(() => {
      pending = null
    })
  return pending
}

/** 退出登录时清掉缓存，避免把上一个账号的可见性带给下一个账号。 */
export function resetClaudePoolAccess(): void {
  visible.value = false
  loaded.value = false
  pending = null
}

export function useClaudePoolAccess() {
  return { visible, loaded, ensureClaudePoolAccess, resetClaudePoolAccess }
}
