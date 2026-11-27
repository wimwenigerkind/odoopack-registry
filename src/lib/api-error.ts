export class ApiError extends Error {
  readonly status: number
  readonly code?: string
  readonly detail: string

  constructor(status: number, detail: string, code?: string) {
    super(detail)
    this.name = "ApiError"
    this.status = status
    this.code = code
    this.detail = detail
  }
}
