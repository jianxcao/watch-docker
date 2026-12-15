import { describe, expect, it, vi } from 'vitest'
import {
  createComposeCreateProgressProtocol,
  type ComposeCreateProgressStatus,
} from './composeCreateProgressProtocol'

describe('composeCreateProgressProtocol', () => {
  it('transitions from connecting to error when socket disconnects before open', async () => {
    let status: ComposeCreateProgressStatus = 'connecting'
    const onError = vi.fn()
    const onAppendLine = vi.fn()

    const protocol = createComposeCreateProgressProtocol({
      onAppendChunk: vi.fn(),
      onAppendLine,
      onStatusChange: (next) => {
        status = next
      },
      getStatus: () => status,
      onSuccess: vi.fn(),
      onError,
      onComplete: vi.fn(),
    })

    await protocol.handleDisconnected()

    expect(status).toBe('error')
    expect(onError).toHaveBeenCalledWith('连接异常断开')
    expect(onAppendLine).toHaveBeenCalled()
  })

  it('ignores disconnect after terminal success frame', async () => {
    let status: ComposeCreateProgressStatus = 'creating'
    const onSuccess = vi.fn()
    const onError = vi.fn()
    const onComplete = vi.fn()

    const protocol = createComposeCreateProgressProtocol({
      onAppendChunk: vi.fn(),
      onAppendLine: vi.fn(),
      onStatusChange: (next) => {
        status = next
      },
      getStatus: () => status,
      onSuccess,
      onError,
      onComplete,
    })

    const frame = new TextEncoder().encode('\x00JSON:{"status":"success","message":"done"}')
    protocol.handleMessage(frame.buffer)
    await protocol.handleDisconnected()

    expect(status).toBe('success')
    expect(onSuccess).toHaveBeenCalledWith('done')
    expect(onComplete).toHaveBeenCalledTimes(1)
    expect(onError).not.toHaveBeenCalled()
  })
})
