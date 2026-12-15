<template>
  <div class="logs-container">
    <Term ref="termRef" :config="termConfig" @ready="handleTermReady" :height="height" />
  </div>
</template>

<script setup lang="ts">
import { useWebSocket } from '@vueuse/core'
import { useMessage } from 'naive-ui'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import Term, { type TermConfig } from './Term/TermView.vue'

interface Props {
  socketUrl?: string
  height?: string
}

const props = withDefaults(defineProps<Props>(), {
  height: 'calc(90vh - 104px)',
})
const emit = defineEmits<{
  status: [payload: { status?: string; message?: string }]
}>()
const message = useMessage()
const termRef = ref<InstanceType<typeof Term>>()
const termReady = ref(false)
const connectionStatus = ref<'CONNECTING' | 'OPEN' | 'CLOSED'>('CLOSED')
let isUnmounted = false
let reconnectTimer: ReturnType<typeof setTimeout> | null = null
const textDecoder = new TextDecoder('utf-8')
const JSON_CONTROL_PREFIX = '\x00JSON:'

const clearReconnectTimer = () => {
  if (reconnectTimer !== null) {
    clearTimeout(reconnectTimer)
    reconnectTimer = null
  }
}

// 终端配置（日志查看模式）
const termConfig: TermConfig = {
  disableStdin: navigator.maxTouchPoints > 0,
  cursorBlink: false,
  fontSize: 13,
  scrollback: 1000,
  convertEol: true,
}

const socketUrlRef = computed(() => props.socketUrl)

const handleBinaryBytes = (bytes: Uint8Array) => {
  if (
    bytes.length >= JSON_CONTROL_PREFIX.length &&
    bytes[0] === 0 &&
    bytes[1] === 0x4a && // J
    bytes[2] === 0x53 && // S
    bytes[3] === 0x4f && // O
    bytes[4] === 0x4e && // N
    bytes[5] === 0x3a // :
  ) {
    const jsonText = textDecoder.decode(bytes.subarray(JSON_CONTROL_PREFIX.length))
    try {
      const parsed = JSON.parse(jsonText) as { status?: string; message?: string }
      emit('status', parsed)
      if (parsed.status === 'success') {
        termRef.value?.writeln(`\r\n\x1b[32m✓ ${parsed.message || '操作完成'}\x1b[0m\r\n`)
      } else if (parsed.status === 'error') {
        termRef.value?.writeln(`\r\n\x1b[31m✗ ${parsed.message || '操作失败'}\x1b[0m\r\n`)
      }
      return
    } catch {
      // 解析失败则忽略控制帧，避免将内部协议文本输出到终端
      return
    }
  }
  termRef.value?.write(bytes)
}

// 使用 VueUse 的 useWebSocket（传入响应式 url 以便切换目标时重连）
const { ws, close: rawClose, open: rawOpen } = useWebSocket(socketUrlRef, {
  autoReconnect: false,
  immediate: false,
  autoConnect: false,

  // 直接处理消息事件，支持 ArrayBuffer、Blob 与文本帧，并拦截 \x00JSON: 控制帧
  onMessage: (socket, event) => {
    if (isUnmounted || socket !== ws.value || !termRef.value || !event.data) {
      return
    }
    if (event.data instanceof ArrayBuffer) {
      handleBinaryBytes(new Uint8Array(event.data))
    } else if (event.data instanceof Blob) {
      event.data.arrayBuffer().then((buffer) => {
        if (isUnmounted || socket !== ws.value || !termRef.value) {
          return
        }
        handleBinaryBytes(new Uint8Array(buffer))
      })
    } else if (typeof event.data === 'string') {
      if (event.data.startsWith(JSON_CONTROL_PREFIX)) {
        handleBinaryBytes(new TextEncoder().encode(event.data))
        return
      }
      termRef.value.write(event.data)
    }
  },
  onConnected: (socket) => {
    if (isUnmounted || socket !== ws.value) {
      return
    }
    connectionStatus.value = 'OPEN'
    termRef.value?.writeln('\x1b[32m已连接到日志流\x1b[0m\r\n')
    // 设置二进制类型为 arraybuffer
    socket.binaryType = 'arraybuffer'
  },
  onDisconnected: (socket) => {
    if (isUnmounted || socket !== ws.value) {
      return
    }
    connectionStatus.value = 'CLOSED'
    termRef.value?.writeln('\r\n\x1b[33m日志流已断开\x1b[0m\r\n')
  },
  onError: (socket) => {
    if (isUnmounted || socket !== ws.value) {
      return
    }
    connectionStatus.value = 'CLOSED'
    termRef.value?.writeln('\r\n\x1b[31m连接错误\x1b[0m\r\n')
    message.error('日志连接失败')
  },
})

const open = () => {
  if (isUnmounted || !socketUrlRef.value) {
    return
  }
  connectionStatus.value = 'CONNECTING'
  rawOpen()
}

const close = () => {
  clearReconnectTimer()
  connectionStatus.value = 'CLOSED'
  rawClose()
}

// 连接状态
const isConnecting = computed(() => connectionStatus.value === 'CONNECTING')
const isConnected = computed(() => connectionStatus.value === 'OPEN')

// 终端就绪回调
const handleTermReady = () => {
  termReady.value = true
  if (socketUrlRef.value) {
    termRef.value?.writeln('\r\n\x1b[33m正在连接日志流...\x1b[0m\r\n')
    open()
  }
}

watch(socketUrlRef, (newUrl, oldUrl) => {
  if (!termReady.value || newUrl === oldUrl) {
    return
  }
  close()
  if (newUrl) {
    termRef.value?.clear()
    termRef.value?.writeln('\r\n\x1b[33m正在重新连接日志流...\x1b[0m\r\n')
    reconnectTimer = setTimeout(() => {
      reconnectTimer = null
      open()
    }, 100)
  }
})

// 重新连接
const handleReconnect = () => {
  close()
  termRef.value?.clear()
  if (!socketUrlRef.value) {
    return
  }
  termRef.value?.writeln('\r\n\x1b[33m正在重新连接日志流...\x1b[0m\r\n')
  // 等待关闭完成后再打开
  reconnectTimer = setTimeout(() => {
    reconnectTimer = null
    open()
  }, 100)
}

onBeforeUnmount(() => {
  isUnmounted = true
  close()
})

// 清空日志
const handleClearLogs = () => {
  termRef.value?.clear()
}

defineExpose({
  close,
  handleReconnect,
  handleClearLogs,
  isConnecting,
  isConnected,
})
</script>

<style scoped lang="less">
.logs-container {
  flex: 1;
  overflow: hidden;
  padding-block: 8px;
}

// 浅色主题适配
:deep([data-theme='light']) {
  .logs-container {
    background: #f8f9fa;
  }
}
</style>
