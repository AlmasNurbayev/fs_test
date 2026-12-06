// Типы для готового бандла swagger-ui-dist: используется только то, что нужно странице API.
declare module 'swagger-ui-dist/swagger-ui-es-bundle.js' {
  interface SwaggerRequest {
    headers: Record<string, string>
    [key: string]: unknown
  }
  interface SwaggerUIOptions {
    domNode: HTMLElement
    url: string
    deepLinking?: boolean
    tryItOutEnabled?: boolean
    requestInterceptor?: (req: SwaggerRequest) => SwaggerRequest
    onComplete?: () => void
  }
  const SwaggerUIBundle: (options: SwaggerUIOptions) => unknown
  export default SwaggerUIBundle
}
