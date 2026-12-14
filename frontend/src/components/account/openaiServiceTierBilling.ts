export const OPENAI_IGNORE_DEFAULT_SERVICE_TIER_DOWNGRADE_EXTRA_KEY =
  'openai_ignore_default_service_tier_downgrade' as const

const OFFICIAL_OPENAI_API_HOST = 'api.openai.com'

/**
 * Reports whether an OpenAI API-key base URL is a valid HTTP(S) URL whose host
 * is neither the official OpenAI API host nor a regional API subdomain. Empty or unparseable
 * values return false.
 */
export function isCustomOpenAIBaseUrl(raw: string | null | undefined): boolean {
  const value = (raw ?? '').trim()
  if (!value) return false
  try {
    const url = new URL(value)
    if (url.protocol !== 'http:' && url.protocol !== 'https:') {
      return false
    }
    const host = url.hostname.toLowerCase().replace(/\.$/, '')
    return !!host && host !== OFFICIAL_OPENAI_API_HOST && !host.endsWith(`.${OFFICIAL_OPENAI_API_HOST}`)
  } catch {
    return false
  }
}
