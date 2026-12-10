import { getCurrentInstance } from 'vue'
import { getEmitter } from '../emitter'

export function useEmitter() {
  const instance = getCurrentInstance()
  // Router guards instantiate stores without a component instance.
  return instance?.appContext.config.globalProperties.emitter || getEmitter()
}
