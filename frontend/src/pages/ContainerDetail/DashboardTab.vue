<template>
  <div class="tab-content dashboard-tab">
    <div v-if="!isRunning" class="empty-container">
      <n-empty description="容器未运行，无法获取资源使用数据" />
    </div>
    <div v-else-if="loading" class="loading-container">
      <n-spin size="large" />
      <div class="mt-4">正在加载资源数据...</div>
    </div>
    <div v-else-if="error" class="error-container">
      <n-result status="error" title="连接失败" :description="error">
        <template #footer>
          <n-button @click="reconnect">重新连接</n-button>
        </template>
      </n-result>
    </div>
    <div v-else-if="detailStats" class="dashboard-content">
      <!-- 顶部资源概览卡片 -->
      <div class="overview-cards">
        <!-- CPU 使用率卡片 -->
        <div class="overview-card cpu-card">
          <div class="card-header">
            <div class="header-left">
              <div class="overview-icon">
                <CpuIcon class="icon" />
              </div>
              <div class="overview-title">CPU使用率</div>
            </div>
            <div class="overview-badge">实时</div>
          </div>
          <div class="card-content">
            <div class="overview-value">{{ cpuPercent.toFixed(2) }}%</div>
            <div class="overview-progress">
              <div
                class="progress-fill"
                :style="{ width: Math.min(100, cpuPercent) + '%' }"
              ></div>
            </div>
          </div>
        </div>

        <!-- 内存使用率卡片 -->
        <div class="overview-card memory-card">
          <div class="card-header">
            <div class="header-left">
              <div class="overview-icon">
                <MemoryUsageIcon class="icon" />
              </div>
              <div class="overview-title">内存使用率</div>
            </div>
            <div class="memory-info">
              {{ formatBytes(memoryUsage) }} /
              {{ formatBytes(detailStats.memory_stats?.limit || 0) }}
            </div>
          </div>
          <div class="card-content">
            <div class="overview-value">{{ memoryPercent.toFixed(2) }}%</div>
            <div class="overview-progress">
              <div
                class="progress-fill progress-fill-memory"
                :style="{ width: Math.min(100, memoryPercent) + '%' }"
              ></div>
            </div>
          </div>
        </div>
      </div>

      <div class="stats-grid">
        <!-- CPU 详细信息 -->
        <div class="stat-card cpu-card">
          <div class="card-header">
            <CpuIcon class="card-icon" />
            <div class="card-title">CPU 详细信息</div>
          </div>
          <div class="detail-section">
            <div class="detail-item">
              <span class="detail-label">CPU 核心数</span>
              <span class="detail-value">{{
                detailStats.cpu_stats?.online_cpus ??
                detailStats.cpu_stats?.cpu_usage?.percpu_usage?.length ??
                0
              }} CPU</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">系统</span>
              <span class="detail-value">{{
                formatDuration((detailStats.cpu_stats?.system_cpu_usage || 0) / 1000000000)
              }}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">用户模式</span>
              <span class="detail-value">{{
                formatDuration((detailStats.cpu_stats?.cpu_usage?.usage_in_usermode || 0) / 1000000000)
              }}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">内核模式</span>
              <span class="detail-value">{{
                formatDuration((detailStats.cpu_stats?.cpu_usage?.usage_in_kernelmode || 0) / 1000000000)
              }}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">CPU限流周期</span>
              <span class="detail-value">{{ detailStats.cpu_stats?.throttling_data?.periods || 0 }}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">CPU限流时间</span>
              <span class="detail-value">{{
                formatDuration((detailStats.cpu_stats?.throttling_data?.throttled_time || 0) / 1000000000)
              }}</span>
            </div>
          </div>
        </div>

        <!-- 内存详细信息 -->
        <div class="stat-card memory-card">
          <div class="card-header">
            <MemoryUsageIcon class="card-icon" />
            <div class="card-title">内存详细信息</div>
          </div>
          <div class="detail-section">
            <div class="detail-item">
              <span class="detail-label">使用中(包括缓存文件)</span>
              <span class="detail-value">{{ formatBytes(detailStats.memory_stats?.usage || 0) }}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">内存限制</span>
              <span class="detail-value">{{ formatBytes(detailStats.memory_stats?.limit || 0) }}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">缓存</span>
              <span class="detail-value">{{
                formatBytes(
                  detailStats.memory_stats?.stats?.file ||
                    detailStats.memory_stats?.stats?.cache ||
                    0,
                )
              }}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">活跃文件</span>
              <span class="detail-value">{{
                formatBytes(detailStats.memory_stats?.stats?.active_file || 0)
              }}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">非活跃文件</span>
              <span class="detail-value">{{
                formatBytes(detailStats.memory_stats?.stats?.inactive_file || 0)
              }}</span>
            </div>
            <!-- <div class="detail-item">
              <span class="detail-label">页进</span>
              <span class="detail-value">{{
                formatBytes(detailStats.memory_stats?.stats?.anon || 0)
              }}</span>
            </div> -->
            <div class="detail-item">
              <span class="detail-label">页面故障</span>
              <span class="detail-value">{{
                formatNumber(detailStats.memory_stats?.stats?.pgfault || 0)
              }}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">主要故障</span>
              <span class="detail-value">{{
                formatNumber(detailStats.memory_stats?.stats?.pgmajfault || 0)
              }}</span>
            </div>
          </div>
        </div>

        <!-- 进程数量 -->
        <div class="stat-card process-card">
          <div class="card-header">
            <HeartLineIcon class="card-icon" />
            <div class="card-title">进程数 (PIDs)</div>
          </div>
          <div class="large-stat">
            <div class="large-stat-value">{{ detailStats.pids_stats?.current ?? 0 }}</div>
            <div class="large-stat-label">当前进程数</div>
          </div>
        </div>

        <!-- 网络 I/O -->
        <div
          class="stat-card network-io-card"
          v-if="detailStats.networks && Object.keys(detailStats.networks).length > 0"
        >
          <div class="card-header">
            <NetworkIOIcon class="card-icon" />
            <div class="card-title">网络 I/O</div>
          </div>
          <div class="detail-section">
            <div class="detail-item highlight">
              <span class="detail-label">下载速率</span>
              <span class="detail-value rate-value"
                >↓ {{ formatBytesPerSecond(networkRxRate) }}</span
              >
            </div>
            <div class="detail-item highlight">
              <span class="detail-label">上传速率</span>
              <span class="detail-value rate-value"
                >↑ {{ formatBytesPerSecond(networkTxRate) }}</span
              >
            </div>
            <div class="detail-item">
              <span class="detail-label">累计接收</span>
              <span class="detail-value">{{ formatBytes(totalNetworkRx) }}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">接收包数</span>
              <span class="detail-value">{{ formatNumber(totalNetworkRxPackets) }} </span>
            </div>
            <div class="detail-item">
              <span class="detail-label">累计发送</span>
              <span class="detail-value">{{ formatBytes(totalNetworkTx) }}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">传输包数</span>
              <span class="detail-value">{{ formatNumber(totalNetworkTxPackets) }} </span>
            </div>
          </div>
        </div>

        <!-- 磁盘 I/O -->
        <div class="stat-card disk-io-card">
          <div class="card-header">
            <DiskIcon class="card-icon" />
            <div class="card-title">磁盘 I/O</div>
          </div>
          <div class="detail-section">
            <div class="detail-item highlight">
              <span class="detail-label">读取速率</span>
              <span class="detail-value rate-value"
                >↓ {{ formatBytesPerSecond(diskReadRate) }}</span
              >
            </div>
            <div class="detail-item highlight">
              <span class="detail-label">写入速率</span>
              <span class="detail-value rate-value"
                >↑ {{ formatBytesPerSecond(diskWriteRate) }}</span
              >
            </div>
            <div class="detail-item">
              <span class="detail-label">累计读取</span>
              <span class="detail-value">{{ formatBytes(blockRead) }}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">累计写入</span>
              <span class="detail-value">{{ formatBytes(blockWrite) }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- 网络接口 -->
      <div
        v-if="detailStats.networks && Object.keys(detailStats.networks).length > 0"
        class="network-card"
      >
        <div class="card-header">
          <NetworkInterfaceIcon class="card-icon" />
          <div class="card-title">网络接口</div>
        </div>
        <div class="network-interfaces">
          <div
            v-for="(network, name) in detailStats.networks"
            :key="name"
            class="network-interface"
          >
            <div class="interface-header">
              <div class="interface-badge">{{ name }}</div>
            </div>
            <div class="interface-stats">
              <div class="interface-stat">
                <span class="stat-label">下载速率:</span>
                <span class="stat-value rate-value">
                  ↓ {{ formatBytesPerSecond(networkInterfaceRates[name]?.rxRate || 0) }}
                </span>
              </div>
              <div class="interface-stat">
                <span class="stat-label">上传速率:</span>
                <span class="stat-value rate-value">
                  ↑ {{ formatBytesPerSecond(networkInterfaceRates[name]?.txRate || 0) }}
                </span>
              </div>
              <div class="interface-stat">
                <span class="stat-label">RX:</span>
                <span class="stat-value">{{ formatBytes(network.rx_bytes) }}</span>
              </div>
              <div class="interface-stat">
                <span class="stat-label">TX:</span>
                <span class="stat-value">{{ formatBytes(network.tx_bytes) }}</span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <div v-else-if="!isConnected" class="error-container">
      <n-result status="info" title="链接断开">
        <template #footer>
          <n-button @click="reconnect">重新连接</n-button>
        </template>
      </n-result>
    </div>
  </div>
</template>

<script setup lang="ts">
import type { ContainerDetailStats } from '@/common/types'
import { API_ENDPOINTS } from '@/constants/api'
import { useSettingStore } from '@/store/setting'
import { useAuthStore } from '@/store/auth'
import { useWebSocket } from '@vueuse/core'
import { useMessage } from 'naive-ui'
import { computed, onBeforeMount, onUnmounted, ref, watch } from 'vue'

// 导入 SVG 图标
import CpuIcon from '@/assets/svg/cpu.svg?component'
import DiskIcon from '@/assets/svg/disk.svg?component'
import HeartLineIcon from '@/assets/svg/hartLine.svg?component'
import MemoryUsageIcon from '@/assets/svg/memoryUsage.svg?component'
import NetworkInterfaceIcon from '@/assets/svg/networkInterface.svg?component'
import NetworkIOIcon from '@/assets/svg/networkIO.svg?component'
import { formatBytes, formatBytesPerSecond, formatDuration, formatNumber } from '@/common/utils'

interface Props {
  isRunning: boolean
  containerId: string
}

const props = defineProps<Props>()
const message = useMessage()
const settingStore = useSettingStore()
const authStore = useAuthStore()

const loading = ref(true)
const error = ref('')
const detailStats = ref<ContainerDetailStats | null>(null)
let reconnectTimer: ReturnType<typeof setTimeout> | null = null

// 保存上一次的统计数据用于计算速率
const prevStats = ref<ContainerDetailStats | null>(null)
const prevTime = ref<number>(0)

// 实时速率
const networkRxRate = ref(0)
const networkTxRate = ref(0)
const networkInterfaceRates = ref<Record<string, { rxRate: number; txRate: number }>>({})

// 磁盘 I/O 速率
const diskReadRate = ref(0)
const diskWriteRate = ref(0)

// 计算 WebSocket URL（未开启认证时也允许无 token 建立连接）
const wsUrl = computed(() => {
  if (!props.isRunning) {
    return undefined
  }

  const token = settingStore.getToken()
  if (authStore.authEnabled && !token) {
    return undefined
  }

  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const host = window.location.host
  const base = `${protocol}//${host}/api/v1${API_ENDPOINTS.CONTAINER_STATS_WS(props.containerId)}`
  return token ? `${base}?token=${encodeURIComponent(token)}` : base
})

const connectionStatus = ref<'CONNECTING' | 'OPEN' | 'CLOSED'>('CLOSED')
let isUnmounted = false

// 使用 VueUse 的 useWebSocket
const { ws, open: rawOpen, close: rawClose } = useWebSocket(wsUrl, {
  // 自动重连配置
  autoReconnect: {
    retries: 5,
    delay: 3000,
    onFailed() {
      if (isUnmounted) {
        return
      }
      console.error('容器统计 WebSocket 重连失败，已达到最大重试次数')
      connectionStatus.value = 'CLOSED'
      loading.value = false
      error.value = '连接失败，已达到最大重试次数'
      message.error('无法连接到容器统计服务')
    },
  },
  // 禁用心跳（统计数据本身就是持续推送的）
  heartbeat: false,
  // 不立即连接，等容器运行时再连接
  immediate: false,
  // URL变化时自动重连
  autoConnect: false,
  // 页面卸载时自动关闭
  autoClose: true,

  // 连接成功回调（保持 loading，直到收到首帧统计数据）
  onConnected(socket) {
    if (isUnmounted || socket !== ws.value) {
      return
    }
    console.log('容器统计 WebSocket 连接已建立')
    connectionStatus.value = 'OPEN'
    error.value = ''
    if (!detailStats.value) {
      loading.value = true
    }
    // 设置二进制类型
    socket.binaryType = 'arraybuffer'
  },

  // 连接断开回调
  onDisconnected(socket, event) {
    if (isUnmounted || socket !== ws.value) {
      return
    }
    console.log('容器统计 WebSocket 连接已断开:', event.code, event.reason)
    connectionStatus.value = 'CLOSED'
    loading.value = false
    if (!error.value) {
      error.value = ''
    }
  },

  // 错误回调
  onError(socket, event) {
    if (isUnmounted || socket !== ws.value) {
      return
    }
    console.error('容器统计 WebSocket 错误:', event)
    connectionStatus.value = 'CLOSED'
    error.value = 'WebSocket 连接错误'
    loading.value = false
    message.error('容器统计连接失败')
  },

  // 消息回调（兼容 ArrayBuffer、Blob 与文本 JSON）
  async onMessage(socket, event) {
    if (isUnmounted || socket !== ws.value) {
      return
    }
    try {
      let rawText: string
      if (event.data instanceof ArrayBuffer) {
        rawText = new TextDecoder('utf-8').decode(event.data)
      } else if (event.data instanceof Blob) {
        rawText = await event.data.text()
        if (isUnmounted || socket !== ws.value) {
          return
        }
      } else if (typeof event.data === 'string') {
        rawText = event.data
      } else {
        return
      }
      const data = JSON.parse(rawText)
      if (isUnmounted || socket !== ws.value) {
        return
      }
      const newStats = data as ContainerDetailStats
      const currentTime = new Date(newStats.read).getTime()

      // 计算速率（如果有上一次的数据）
      if (prevStats.value && prevTime.value) {
        const timeDiff = (currentTime - prevTime.value) / 1000 // 转换为秒

        if (timeDiff > 0) {
          calculateNetworkStats(timeDiff, newStats)
          calculateDiskStats(timeDiff, newStats)
        }
      }

      // 保存当前数据供下次计算使用
      prevStats.value = newStats
      prevTime.value = currentTime

      detailStats.value = newStats
      loading.value = false

      // 数据接收成功，清除错误
      if (error.value) {
        error.value = ''
      }
    } catch (err) {
      console.error('解析统计数据失败:', err)
    }
  },
})

function calculateDiskStats(timeDiff: number, newStats: ContainerDetailStats) {
  if (!prevStats.value?.blkio_stats || !newStats.blkio_stats) {
    return
  }
  // 计算磁盘 I/O 速率
  const prevRead =
    prevStats.value.blkio_stats.io_service_bytes_recursive
      ?.filter((item) => item.op === 'read' || item.op === 'Read')
      .reduce((sum, item) => sum + item.value, 0) || 0
  const prevWrite =
    prevStats.value.blkio_stats.io_service_bytes_recursive
      ?.filter((item) => item.op === 'write' || item.op === 'Write')
      .reduce((sum, item) => sum + item.value, 0) || 0
  const currentRead =
    newStats.blkio_stats.io_service_bytes_recursive
      ?.filter((item) => item.op === 'read' || item.op === 'Read')
      .reduce((sum, item) => sum + item.value, 0) || 0
  const currentWrite =
    newStats.blkio_stats.io_service_bytes_recursive
      ?.filter((item) => item.op === 'write' || item.op === 'Write')
      .reduce((sum, item) => sum + item.value, 0) || 0

  diskReadRate.value = Math.max(0, (currentRead - prevRead) / timeDiff)
  diskWriteRate.value = Math.max(0, (currentWrite - prevWrite) / timeDiff)
}

function calculateNetworkStats(timeDiff: number, newStats: ContainerDetailStats) {
  if (!prevStats.value?.networks || !newStats.networks) {
    return
  }
  // 计算总网络速率
  const prevRx = Object.values(prevStats.value.networks).reduce((sum, net) => sum + net.rx_bytes, 0)
  const prevTx = Object.values(prevStats.value.networks).reduce((sum, net) => sum + net.tx_bytes, 0)
  const currentRx = Object.values(newStats.networks).reduce((sum, net) => sum + net.rx_bytes, 0)
  const currentTx = Object.values(newStats.networks).reduce((sum, net) => sum + net.tx_bytes, 0)

  networkRxRate.value = Math.max(0, (currentRx - prevRx) / timeDiff)
  networkTxRate.value = Math.max(0, (currentTx - prevTx) / timeDiff)

  // 计算每个网络接口的速率
  const rates: Record<string, { rxRate: number; txRate: number }> = {}
  Object.keys(newStats.networks).forEach((interfaceName) => {
    const current = newStats.networks![interfaceName]
    const prev = prevStats.value?.networks![interfaceName]

    if (prev) {
      rates[interfaceName] = {
        rxRate: Math.max(0, (current.rx_bytes - prev.rx_bytes) / timeDiff),
        txRate: Math.max(0, (current.tx_bytes - prev.tx_bytes) / timeDiff),
      }
    } else {
      rates[interfaceName] = { rxRate: 0, txRate: 0 }
    }
  })
  networkInterfaceRates.value = rates
}

// 连接状态
const isConnected = computed(() => connectionStatus.value === 'OPEN')

// 启动连接
const connect = () => {
  if (isUnmounted || isConnected.value || !props.isRunning) {
    return
  }
  if (wsUrl.value) {
    connectionStatus.value = 'CONNECTING'
    loading.value = true
    error.value = ''
    rawOpen()
  }
}

// 断开连接
const disconnect = () => {
  if (reconnectTimer) {
    clearTimeout(reconnectTimer)
    reconnectTimer = null
  }
  connectionStatus.value = 'CLOSED'
  rawClose()
  detailStats.value = null
  prevStats.value = null
  prevTime.value = 0
  networkRxRate.value = 0
  networkTxRate.value = 0
  networkInterfaceRates.value = {}
  diskReadRate.value = 0
  diskWriteRate.value = 0
}

// 重新连接
const reconnect = () => {
  disconnect()
  reconnectTimer = setTimeout(() => {
    reconnectTimer = null
    connect()
  }, 100)
}

// 计算 CPU 使用率
const cpuPercent = computed(() => {
  if (!detailStats.value) {
    return 0
  }

  const cpuDelta =
    (detailStats.value.cpu_stats?.cpu_usage?.total_usage ?? 0) -
    (detailStats.value.precpu_stats?.cpu_usage?.total_usage ?? 0)
  const systemDelta =
    (detailStats.value.cpu_stats?.system_cpu_usage ?? 0) -
    (detailStats.value.precpu_stats?.system_cpu_usage ?? 0)

  if (systemDelta > 0 && cpuDelta >= 0) {
    const cpuCount =
      detailStats.value.cpu_stats?.online_cpus ||
      detailStats.value.cpu_stats?.cpu_usage?.percpu_usage?.length ||
      1
    return (cpuDelta / systemDelta) * cpuCount * 100.0
  }

  return 0
})

// 计算内存使用率
const memoryUsage = computed(() => {
  if (!detailStats.value?.memory_stats?.limit) {
    return 0
  }

  const usage = detailStats.value.memory_stats.usage || 0

  // 减去缓存
  const cache =
    detailStats.value.memory_stats.stats?.inactive_file ||
    detailStats.value.memory_stats.stats?.cache ||
    0
  const actualUsage = usage > cache ? usage - cache : usage
  return actualUsage
})

const memoryPercent = computed(() => {
  if (!detailStats.value?.memory_stats?.limit) {
    return 0
  }
  const limit = detailStats.value.memory_stats.limit

  return (memoryUsage.value / limit) * 100
})

// 计算网络总接收字节
const totalNetworkRx = computed(() => {
  if (!detailStats.value || !detailStats.value.networks) {
    return 0
  }
  return Object.values(detailStats.value.networks).reduce((sum, net) => sum + net.rx_bytes, 0)
})

// 计算网络总接收包数
const totalNetworkRxPackets = computed(() => {
  if (!detailStats.value || !detailStats.value.networks) {
    return 0
  }
  return Object.values(detailStats.value.networks).reduce((sum, net) => sum + net.rx_packets, 0)
})

// 计算网络总发送字节
const totalNetworkTx = computed(() => {
  if (!detailStats.value || !detailStats.value.networks) {
    return 0
  }
  return Object.values(detailStats.value.networks).reduce((sum, net) => sum + net.tx_bytes, 0)
})

// 计算网络总发送包数
const totalNetworkTxPackets = computed(() => {
  if (!detailStats.value || !detailStats.value.networks) {
    return 0
  }
  return Object.values(detailStats.value.networks!).reduce((sum, net) => sum + net.tx_packets, 0)
})

// 计算块读取字节
const blockRead = computed(() => {
  if (!detailStats.value?.blkio_stats?.io_service_bytes_recursive) {
    return 0
  }
  return detailStats.value.blkio_stats.io_service_bytes_recursive
    .filter((item) => item.op === 'read' || item.op === 'Read')
    .reduce((sum, item) => sum + item.value, 0)
})

// 计算块写入字节
const blockWrite = computed(() => {
  if (!detailStats.value?.blkio_stats?.io_service_bytes_recursive) {
    return 0
  }
  return detailStats.value.blkio_stats.io_service_bytes_recursive
    .filter((item) => item.op === 'write' || item.op === 'Write')
    .reduce((sum, item) => sum + item.value, 0)
})

// 监听运行状态变化
watch(
  () => props.isRunning,
  (newVal) => {
    if (newVal) {
      connect()
    } else {
      disconnect()
    }
  },
  { immediate: false }, // 立即执行一次
)

// 切换容器时重连统计 WebSocket
watch(
  () => props.containerId,
  (newId, oldId) => {
    if (newId && newId !== oldId) {
      disconnect()
      if (props.isRunning) {
        connect()
      }
    }
  },
)

onBeforeMount(() => {
  connect()
})

onUnmounted(() => {
  isUnmounted = true
  disconnect()
})
</script>

<style scoped lang="less">
@import './DashboardTab.less';
</style>
