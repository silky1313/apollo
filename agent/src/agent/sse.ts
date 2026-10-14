export function contentEvent(content: string): string {
  return `data: ${JSON.stringify({ content })}\n\n`
}

export function doneEvent(): string {
  return "data: [DONE]\n\n"
}

export function errorEvent(message: string): string {
  return `data: ${JSON.stringify({ error: message })}\n\n`
}
