export function requestMessage(cause: unknown) {
  return cause instanceof Error ? cause.message : '请求失败，请重试。'
}
