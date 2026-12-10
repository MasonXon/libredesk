import mitt from 'mitt'

export let emitter = mitt()

export const getEmitter = () => emitter
