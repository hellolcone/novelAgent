import { ApiError } from '@/types/api'
import type { ApiEnvelope } from '@/types/api'
import type { RunAgentBody, RunAgentEvent } from '@/types/agent'
import { CSRF_HEADER_NAME, CSRF_HEADER_VALUE, triggerUnauthorized } from '@/api/client'

export interface StreamAgentOptions {
  novelId: number
  body: RunAgentBody
  signal?: AbortSignal
  onEvent: (event: RunAgentEvent) => void
}

function parseSSEBlock(rawBlock: string): RunAgentEvent | null {
  const lines = rawBlock.split(/\r?\n/)
  let eventName = ''
  const dataLines: string[] = []

  for (const line of lines) {
    if (!line || line.startsWith(':')) continue
    if (line.startsWith('event:')) {
      eventName = line.slice(6).trim()
    } else if (line.startsWith('data:')) {
      // 按 WHATWG SSE 规范仅剥离冒号后最多 1 个空格，保留模型输出的前导缩进
      dataLines.push(line.startsWith('data: ') ? line.slice(6) : line.slice(5))
    }
  }

  if (dataLines.length === 0) return null
  const joined = dataLines.join('\n')
  const trimmed = joined.trim()
  if (!trimmed || trimmed === '[DONE]') return null

  try {
    const parsed = JSON.parse(trimmed) as Partial<RunAgentEvent>
    return {
      type: parsed.type ?? ((eventName as RunAgentEvent['type']) || 'delta'),
      run_id: parsed.run_id ?? 0,
      role: parsed.role ?? 'writer',
      step: parsed.step ?? 1,
      delta: parsed.delta ?? '',
      message: parsed.message ?? '',
    }
  } catch {
    return {
      type: (eventName as RunAgentEvent['type']) || 'delta',
      run_id: 0,
      role: 'writer',
      step: 1,
      delta: joined,
      message: '',
    }
  }
}

/**
 * Streams `POST /api/novels/:novel_id/agent/run` over fetch + ReadableStream.
 * Native EventSource cannot send POST bodies or Authorization headers.
 */
export async function streamAgentRun(options: StreamAgentOptions): Promise<void> {
  const { novelId, body, signal, onEvent } = options

  const response = await fetch(`/api/novels/${novelId}/agent/run`, {
    method: 'POST',
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'text/event-stream',
      [CSRF_HEADER_NAME]: CSRF_HEADER_VALUE,
    },
    body: JSON.stringify(body),
    signal,
  })

  if (response.status === 401) {
    triggerUnauthorized()
  }

  if (!response.ok) {
    let errMsg = `Agent 流请求失败 (HTTP ${response.status})`
    let errCode = response.status
    // 一次性读取文本再尝试 JSON 解析，避免先 response.json() 失败后再 response.text() 触发 body stream already read
    const rawText = await response.text().catch(() => '')
    if (rawText) {
      try {
        const errJson = JSON.parse(rawText) as ApiEnvelope<unknown>
        if (errJson?.msg) errMsg = errJson.msg
        if (errJson?.code) errCode = errJson.code
      } catch {
        errMsg = rawText.slice(0, 200)
      }
    }
    throw new ApiError(errCode, errMsg, response.status)
  }

  const contentType = response.headers.get('content-type') ?? ''
  if (!contentType.includes('text/event-stream') && contentType.includes('application/json')) {
    const jsonBody = (await response.json().catch(() => null)) as ApiEnvelope<unknown> | null
    if (jsonBody && typeof jsonBody.code === 'number' && jsonBody.code !== 0) {
      throw new ApiError(jsonBody.code, jsonBody.msg || 'Agent 调用返回异常')
    }
    return
  }

  if (!response.body) {
    throw new ApiError(500, '浏览器不支持流式响应读取')
  }

  const reader = response.body.getReader()
  const decoder = new TextDecoder('utf-8')
  let buffer = ''
  let streamDone = false

  try {
    while (true) {
      const { value, done } = await reader.read()
      if (done) {
        streamDone = true
        break
      }

      buffer += decoder.decode(value, { stream: true })
      const blocks = buffer.split(/\r?\n\r?\n/)
      buffer = blocks.pop() ?? ''

      for (const block of blocks) {
        const evt = parseSSEBlock(block)
        if (evt) {
          onEvent(evt)
        }
      }
    }

    buffer += decoder.decode()
    if (buffer.trim()) {
      const tailEvt = parseSSEBlock(buffer)
      if (tailEvt) {
        onEvent(tailEvt)
      }
    }
  } finally {
    if (!streamDone) {
      await reader.cancel().catch(() => {})
    }
    reader.releaseLock()
  }
}
