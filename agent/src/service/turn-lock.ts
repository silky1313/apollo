import { ApplicationError } from "./errors.js"

export class TurnLock {
  private readonly running = new Set<string>()

  claim(userId: number, chatId: string): () => void {
    const key = `${userId}/${chatId}`
    if (this.running.has(key)) throw new ApplicationError("chat.busy")
    this.running.add(key)
    return () => {
      this.running.delete(key)
    }
  }
}
