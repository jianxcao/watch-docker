<template>
  <div
    class="compose-card"
    :data-theme="settingStore.setting.theme"
    :class="[
      'card-status-' + project.status,
      { 'card-updating': loading, 'card-operating': isOperating },
    ]"
    @click="handleCardClick"
  >
    <!-- 操作进度条 -->
    <div v-if="isOperating" class="operation-progress-bar">
      <div class="progress-bar-inner"></div>
    </div>

    <div class="card-content">
      <!-- 项目头部信息 -->
      <div class="project-header">
        <!-- 渐变图标容器 -->
        <div class="project-logo" :class="'logo-' + project.status">
          <n-icon size="20" class="logo-icon">
            <ComposeIcon />
          </n-icon>
        </div>

        <!-- 项目信息区域 -->
        <div class="project-info">
          <!-- 标题和菜单 -->
          <div class="project-title-row">
            <div class="project-name">{{ project.name }}</div>
            <n-dropdown
              :options="dropdownOptions"
              :render-option="renderComposeDropdownOption"
              @select="handleMenuSelect"
              trigger="click"
            >
              <n-button quaternary circle size="small" class="menu-btn" @click.stop>
                <template #icon>
                  <n-icon>
                    <MenuIcon />
                  </n-icon>
                </template>
              </n-button>
            </n-dropdown>
          </div>

          <!-- 状态和容器信息 -->
          <div class="project-meta">
            <div class="status-badge" :class="'status-' + project.status">
              <span class="status-dot"></span>
              <span class="status-text">{{ getStatusText(project.status) }}</span>
            </div>

            <div class="container-counts">
              <div class="count-badge total-count">
                <n-icon size="12" class="count-icon">
                  <LayersOutline />
                </n-icon>
                <span>{{ project.createdCount + project.runningCount + project.exitedCount }}</span>
              </div>
              <div
                class="count-badge running-count"
                :class="{ 'has-running': project.runningCount > 0 }"
              >
                <span class="running-dot"></span>
                <span>{{ project.runningCount }}</span>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- 操作按钮区域 -->
      <div class="action-buttons" @click.stop>
        <n-button
          v-if="project.status === 'exited' || project.status === 'partial'"
          text
          class="action-btn"
          :disabled="isOperating"
          @click="handleMenuSelect('start')"
        >
          <template #icon>
            <n-icon>
              <PlayOutline />
            </n-icon>
          </template>
          启动
        </n-button>
        <n-button
          v-if="project.status === 'running' || project.status === 'partial'"
          text
          class="action-btn"
          :disabled="isOperating"
          @click="handleMenuSelect('stop')"
        >
          <template #icon>
            <n-icon>
              <StopOutline />
            </n-icon>
          </template>
          停止
        </n-button>
        <n-button
          v-if="project.status === 'running'"
          text
          class="action-btn"
          :disabled="isOperating"
          @click="handleMenuSelect('restart')"
        >
          <template #icon>
            <n-icon>
              <ReloadOutline />
            </n-icon>
          </template>
          重启
        </n-button>
        <n-tooltip
          v-if="
            project.status === 'unknown' ||
            project.status === 'exited' ||
            project.status === 'draft'
          "
          :disabled="!cardActionState.createTooltip"
          trigger="hover"
        >
          <template #trigger>
            <span class="action-btn-wrapper">
              <n-button
                text
                class="action-btn"
                :title="cardActionState.createTooltip"
                :disabled="!cardActionState.canCreate"
                @click="handleMenuSelect('create')"
              >
                <template #icon>
                  <n-icon>
                    <RefreshOutline />
                  </n-icon>
                </template>
                创建
              </n-button>
            </span>
          </template>
          {{ cardActionState.createTooltip }}
        </n-tooltip>
        <n-button text class="action-btn" @click="handleMenuSelect('view-logs')">
          <template #icon>
            <n-icon>
              <LogIcon />
            </n-icon>
          </template>
          日志
        </n-button>
      </div>
    </div>

    <!-- 操作状态浮层 -->
    <Transition name="op-fade">
      <div v-if="isOperating" class="operation-overlay">
        <div class="operation-overlay-content">
          <div class="operation-spinner"></div>
          <span class="operation-text">{{ operationText }}</span>
        </div>
      </div>
    </Transition>
  </div>

  <!-- Pull 日志弹窗 -->
  <ComposePullLogsModal v-model:show="showPullLogs" :project="project" />
  <!-- Create 日志弹窗 -->
  <ComposeCreateLogsModal v-model:show="showCreateLogs" :project="project" />
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useMessage } from 'naive-ui'
import { useSettingStore } from '@/store/setting'
import { useComposeStore } from '@/store/compose'
import type { ComposeProject, ComposeOperationState } from '@/common/types'

import ComposeIcon from '@/assets/svg/compose.svg?component'
import {
  LayersOutline,
  PlayOutline,
  StopOutline,
  RefreshOutline,
  ReloadOutline,
} from '@vicons/ionicons5'
import LogIcon from '@/assets/svg/log.svg?component'
import MenuIcon from '@/assets/svg/overflowMenuVertical.svg?component'
import { useCompose } from '@/hooks/useCompose'
import ComposePullLogsModal from '@/components/ComposePullLogsModal.vue'
import ComposeCreateLogsModal from '@/components/ComposeCreateLogsModal.vue'
import {
  buildComposeCardActionState,
  dispatchComposeCardAction,
  renderComposeDropdownOption,
} from './composeActionMenus'

const { handleStart, handleStop, handleRestart, handleDelete } = useCompose()
const route = useRoute()
const router = useRouter()
const message = useMessage()
const showPullLogs = ref(false)
const showCreateLogs = ref(false)
const composeStore = useComposeStore()

interface Props {
  project: ComposeProject
  loading?: boolean
}

const emit = defineEmits(['log'])

const props = defineProps<Props>()
const settingStore = useSettingStore()

// 操作状态
const operationState = computed<ComposeOperationState>(() =>
  composeStore.getOperationState(props.project.name),
)
const isOperating = computed(() => operationState.value.type !== 'idle')

const operationTextMap: Record<string, string> = {
  starting: '启动中...',
  stopping: '停止中...',
  restarting: '重启中...',
  creating: '创建中...',
  pulling: '拉取镜像中...',
  deleting: '删除中...',
}

const operationText = computed(() => operationTextMap[operationState.value.type] ?? '')

let pullingProjectName = ''

// 当 pull 弹窗关闭时清除 pulling 状态
watch(showPullLogs, (newVal) => {
  if (!newVal && pullingProjectName) {
    if (composeStore.getOperationState(pullingProjectName).type === 'pulling') {
      composeStore.clearOperationState(pullingProjectName)
    }
    pullingProjectName = ''
  }
})

onBeforeUnmount(() => {
  if (pullingProjectName) {
    if (composeStore.getOperationState(pullingProjectName).type === 'pulling') {
      composeStore.clearOperationState(pullingProjectName)
    }
    pullingProjectName = ''
  }
})

// 获取状态文本
const getStatusText = (status: string) => {
  const statusMap: Record<string, string> = {
    running: '运行中',
    partial: '部分运行',
    exited: '已停止',
    paused: '暂停',
    draft: '草稿',
    created_stack: '创建中',
    unknown: '未知',
  }
  return statusMap[status] || '未知'
}

// 卡片操作能力与下拉菜单选项
const cardActionState = computed(() =>
  buildComposeCardActionState(props.project, isOperating.value, LogIcon),
)
const dropdownOptions = computed(() => cardActionState.value.dropdownOptions)

// 处理卡片点击，跳转到详情页
const handleCardClick = () => {
  router.push({
    name: 'compose-detail',
    params: {
      projectName: props.project.name,
    },
    query: route.query,
  })
}

// 处理菜单选择
const handleMenuSelect = (key: string) => {
  dispatchComposeCardAction(key, props.project, {
    onStart: handleStart,
    onStop: handleStop,
    onRestart: handleRestart,
    onDelete: handleDelete,
    onLogs: () => emit('log'),
    onCreate: () => {
      showCreateLogs.value = true
    },
    onPull: (project) => {
      pullingProjectName = project.name
      composeStore.setOperationState(project.name, { type: 'pulling' })
      showPullLogs.value = true
    },
    onUnsupported: (msg) => {
      message.warning(msg)
    },
  })
}
</script>

<style scoped lang="less">
.compose-card {
  position: relative;
  border-radius: 14px;
  transition: all 0.3s ease;
  overflow: hidden;
  color: var(--text-color-1);
  border: 1px solid rgba(49, 65, 88, 0.5);
  background: rgba(29, 41, 61, 0.5);
  min-width: 320px;
  cursor: pointer;

  &:hover {
    transform: translateY(-2px);
    box-shadow: var(--box-shadow-1);
  }

  .operation-progress-bar {
    height: 3px;
    width: 100%;
    background: rgba(59, 130, 246, 0.15);
    overflow: hidden;

    .progress-bar-inner {
      height: 100%;
      width: 40%;
      background: linear-gradient(90deg, #3b82f6, #60a5fa, #3b82f6);
      border-radius: 2px;
      animation: compose-progress-slide 1.5s ease-in-out infinite;
    }
  }

  @keyframes compose-progress-slide {
    0% {
      transform: translateX(-100%);
    }
    100% {
      transform: translateX(350%);
    }
  }

  .operation-overlay {
    position: absolute;
    bottom: 0;
    left: 0;
    right: 0;
    z-index: 10;
    background: rgba(15, 23, 42, 0.75);
    backdrop-filter: blur(8px);
    -webkit-backdrop-filter: blur(8px);
    border-top: 1px solid rgba(59, 130, 246, 0.2);
    padding: 10px 16px;

    .operation-overlay-content {
      display: flex;
      align-items: center;
      gap: 8px;
    }

    .operation-spinner {
      width: 14px;
      height: 14px;
      border: 2px solid rgba(96, 165, 250, 0.25);
      border-top-color: #60a5fa;
      border-radius: 50%;
      animation: compose-spin 0.8s linear infinite;
      flex-shrink: 0;
    }

    .operation-text {
      font-size: 13px;
      color: #93c5fd;
      font-weight: 500;
      letter-spacing: 0.01em;
    }
  }

  @keyframes compose-spin {
    to {
      transform: rotate(360deg);
    }
  }

  .op-fade-enter-active {
    transition: all 0.25s ease-out;
  }
  .op-fade-leave-active {
    transition: all 0.2s ease-in;
  }
  .op-fade-enter-from {
    opacity: 0;
    transform: translateY(8px);
  }
  .op-fade-leave-to {
    opacity: 0;
    transform: translateY(8px);
  }

  &.card-operating {
    .card-content {
      opacity: 0.85;
    }
  }

  .card-content {
    display: flex;
    flex-direction: column;
  }

  .project-header {
    display: flex;
    gap: 16px;
    padding: 21px;
    align-items: flex-start;

    // 渐变图标容器
    .project-logo {
      width: 48px;
      height: 48px;
      border-radius: 14px;
      display: flex;
      align-items: center;
      justify-content: center;
      border: 1px solid rgba(69, 85, 108, 0.3);
      flex-shrink: 0;
      box-shadow:
        0px 4px 6px -4px rgba(0, 188, 125, 0.2),
        0px 10px 15px -3px rgba(0, 188, 125, 0.2);

      .logo-icon {
        color: #ffffff;
      }

      &.logo-running,
      &.logo-partial {
        background: linear-gradient(135deg, rgba(0, 153, 102, 1) 0%, rgba(0, 122, 85, 1) 100%);
        box-shadow:
          0px 4px 6px -4px rgba(0, 188, 125, 0.2),
          0px 10px 15px -3px rgba(0, 188, 125, 0.2);
      }

      &.logo-exited,
      &.logo-unknown {
        background: linear-gradient(135deg, rgba(49, 65, 88, 1) 0%, rgba(49, 65, 88, 0.5) 100%);
        box-shadow:
          0px 4px 6px -4px rgba(98, 116, 142, 0.1),
          0px 10px 15px -3px rgba(98, 116, 142, 0.1);
      }

      &.logo-draft,
      &.logo-created_stack {
        background: linear-gradient(135deg, rgba(225, 113, 0, 1) 0%, rgba(187, 77, 0, 1) 100%);
        box-shadow:
          0px 4px 6px -4px rgba(254, 154, 0, 0.2),
          0px 10px 15px -3px rgba(254, 154, 0, 0.2);
      }
    }

    // 项目信息区域
    .project-info {
      flex: 1;
      display: flex;
      flex-direction: column;
      gap: 12px;
      min-width: 0;

      .project-title-row {
        display: flex;
        justify-content: space-between;
        align-items: center;
        gap: 8px;

        .project-name {
          font-size: 17px;
          font-weight: 400;
          line-height: 1.5;
          letter-spacing: -0.05em;
          overflow: hidden;
          text-overflow: ellipsis;
          white-space: nowrap;
        }

        .menu-btn {
          flex-shrink: 0;
        }
      }

      .project-meta {
        display: flex;
        align-items: center;
        gap: 8px;

        .status-badge {
          display: flex;
          align-items: center;
          gap: 6px;
          padding: 0 10px;
          height: 34px;
          border-radius: 10px;
          font-size: 14px;
          line-height: 1.428;
          letter-spacing: -0.01em;
          box-shadow:
            0px 1px 2px -1px rgba(0, 0, 0, 0.1),
            0px 1px 3px 0px rgba(0, 0, 0, 0.1);

          .status-dot {
            width: 6px;
            height: 6px;
            border-radius: 50%;
          }

          &.status-running,
          &.status-partial {
            background: rgba(0, 188, 125, 0.1);
            border: 1px solid rgba(0, 188, 125, 0.2);

            .status-dot {
              background: #00bc7d;
              opacity: 0.5;
            }

            .status-text {
              color: #00d492;
            }
          }

          &.status-exited,
          &.status-draft,
          &.status-created_stack,
          &.status-unknown {
            background: rgba(98, 116, 142, 0.1);
            border: 1px solid rgba(98, 116, 142, 0.2);

            .status-dot {
              background: #62748e;
            }

            .status-text {
              color: #90a1b9;
            }
          }

          &.status-paused {
            background: rgba(254, 154, 0, 0.1);
            border: 1px solid rgba(254, 154, 0, 0.2);

            .status-dot {
              background: #fe9a00;
            }

            .status-text {
              color: #ffb900;
            }
          }
        }

        .container-counts {
          display: flex;
          align-items: center;
          gap: 6px;

          .count-badge {
            display: flex;
            align-items: center;
            gap: 6px;
            padding: 0 8px;
            height: 30px;
            border-radius: 8px;
            font-size: 14px;
            line-height: 1.428;

            &.total-count {
              background: rgba(49, 65, 88, 0.4);
              border: 1px solid rgba(69, 85, 108, 0.3);

              .count-icon {
                color: #90a1b9;
              }

              span {
                color: #cad5e2;
              }
            }

            &.running-count {
              background: rgba(0, 188, 125, 0.1);
              border: 1px solid rgba(0, 188, 125, 0.2);

              .running-dot {
                width: 6px;
                height: 6px;
                border-radius: 50%;
                background: #00bc7d;
              }

              span {
                color: #00d492;
              }

              &.has-running {
                box-shadow:
                  0px 1px 2px -1px rgba(0, 188, 125, 0.5),
                  0px 1px 3px 0px rgba(0, 188, 125, 0.5);
              }
            }
          }
        }
      }
    }
  }

  // 操作按钮区域
  .action-buttons {
    display: flex;
    border-top: 1px solid rgba(49, 65, 88, 0.5);
    background: rgba(29, 41, 61, 0.8);
    padding: 0 20px;
    gap: 4px;

    .action-btn-wrapper {
      flex: 1;
      display: flex;
    }

    .action-btn {
      flex: 1;
      width: 100%;
      height: 56px;
      border-radius: 8px;
      color: #90a1b9;
      font-size: 14px;
      font-weight: 500;
      line-height: 1.428;
      letter-spacing: -0.01em;
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      gap: 4px;

      &:hover {
        background: rgba(49, 65, 88, 0.3);
        color: #cad5e2;
      }

      :deep(.n-button__icon) {
        margin: 0;
      }
    }
  }
}

// 亮色主题适配
.compose-card[data-theme='light'] {
  border-color: rgba(226, 232, 240, 1);
  background: rgba(248, 250, 252, 1);

  .project-header {
    .project-logo {
      // 在浅色主题下，保持渐变背景但图标保持白色以确保对比度
      .logo-icon {
        color: #ffffff;
      }

      // 针对不同状态优化边框颜色
      &.logo-running,
      &.logo-partial {
        border-color: rgba(0, 188, 125, 0.3);
      }

      &.logo-exited,
      &.logo-unknown {
        border-color: rgba(98, 116, 142, 0.3);
      }

      &.logo-draft,
      &.logo-created_stack {
        border-color: rgba(254, 154, 0, 0.3);
      }
    }

    .project-info {
      .project-title-row {
        .project-name {
          color: #1e293b;
        }
      }

      .project-meta {
        .status-badge {
          // 浅色主题下的状态标签优化
          &.status-running,
          &.status-partial {
            background: rgba(0, 188, 125, 0.15);
            border-color: rgba(0, 188, 125, 0.3);

            .status-text {
              color: #00875a;
            }
          }

          &.status-exited,
          &.status-unknown {
            background: rgba(98, 116, 142, 0.15);
            border-color: rgba(98, 116, 142, 0.3);

            .status-text {
              color: #475569;
            }
          }

          &.status-paused {
            background: rgba(254, 154, 0, 0.15);
            border-color: rgba(254, 154, 0, 0.3);

            .status-text {
              color: #b76e00;
            }
          }
        }

        .container-counts {
          .count-badge {
            &.total-count {
              background: rgba(148, 163, 184, 0.15);
              border-color: rgba(148, 163, 184, 0.3);

              .count-icon {
                color: #64748b;
              }

              span {
                color: #475569;
              }
            }

            &.running-count {
              background: rgba(0, 188, 125, 0.15);
              border-color: rgba(0, 188, 125, 0.3);

              span {
                color: #00875a;
              }
            }
          }
        }
      }
    }
  }

  .action-buttons {
    border-top-color: rgba(226, 232, 240, 1);
    background: rgba(241, 245, 249, 1);

    .action-btn {
      color: #64748b;

      &:hover {
        background: rgba(226, 232, 240, 0.5);
        color: #334155;
      }
    }
  }

  .operation-progress-bar {
    background: rgba(59, 130, 246, 0.1);

    .progress-bar-inner {
      background: linear-gradient(90deg, #2563eb, #3b82f6, #2563eb);
    }
  }

  .operation-overlay {
    background: rgba(248, 250, 252, 0.85);
    border-top-color: rgba(59, 130, 246, 0.15);

    .operation-spinner {
      border-color: rgba(37, 99, 235, 0.2);
      border-top-color: #2563eb;
    }

    .operation-text {
      color: #2563eb;
    }
  }
}
</style>
