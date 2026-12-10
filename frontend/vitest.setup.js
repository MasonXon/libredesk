// Node 26 defines a global localStorage that stays undefined unless the process
// runs with --localstorage-file, and in vitest's jsdom environment window is the
// global object, so jsdom's own storage is shadowed by it. Install a plain
// in-memory implementation for the tests that use web storage.
class MemoryStorage {
  #items = new Map()

  get length () {
    return this.#items.size
  }

  key (index) {
    return [...this.#items.keys()][index] ?? null
  }

  getItem (key) {
    return this.#items.get(String(key)) ?? null
  }

  setItem (key, value) {
    this.#items.set(String(key), String(value))
  }

  removeItem (key) {
    this.#items.delete(String(key))
  }

  clear () {
    this.#items.clear()
  }
}

if (!globalThis.localStorage) {
  Object.defineProperty(globalThis, 'localStorage', {
    value: new MemoryStorage(),
    configurable: true,
  })
}
