export const OPENAI_IMAGE_SIZE_TIERS = ['1K', '2K', '4K', '8K'] as const

// Missing settings preserve historical capability; 8K is always explicit opt-in.
export const DEFAULT_OPENAI_IMAGE_SIZE_TIERS = ['1K', '2K', '4K'] as const

export type OpenAIImageSizeTier = (typeof OPENAI_IMAGE_SIZE_TIERS)[number]

export const OPENAI_IMAGE_SIZE_TIERS_EXTRA_KEY = 'openai_image_size_tiers'

// 按档位排序读取配置；未配置、空列表或无有效档位仅允许历史三档，不自动开放 8K。
export function readOpenAIImageSizeTiers(extra: unknown): OpenAIImageSizeTier[] {
  const raw = (extra as Record<string, unknown> | null | undefined)?.[OPENAI_IMAGE_SIZE_TIERS_EXTRA_KEY]
  const values = Array.isArray(raw)
    ? raw.filter((item): item is string => typeof item === 'string').map(item => item.trim().toUpperCase())
    : []
  const tiers = OPENAI_IMAGE_SIZE_TIERS.filter(tier => values.includes(tier))
  return tiers.length > 0 ? tiers : [...DEFAULT_OPENAI_IMAGE_SIZE_TIERS]
}

export function normalizeOpenAIImageSizeTiers(tiers: readonly string[]): OpenAIImageSizeTier[] {
  return OPENAI_IMAGE_SIZE_TIERS.filter(tier => tiers.includes(tier))
}

// 历史三档可省略键；含 8K 的选择必须持久化，即使四档全选也不能清除显式授权。
export function openAIImageSizeTiersPayload(tiers: readonly string[]): OpenAIImageSizeTier[] | null {
  const normalized = normalizeOpenAIImageSizeTiers(tiers)
  if (normalized.length === 0 || (normalized.length === DEFAULT_OPENAI_IMAGE_SIZE_TIERS.length && !normalized.includes('8K'))) {
    return null
  }
  return normalized
}

export function applyOpenAIImageSizeTiersToExtra(extra: Record<string, unknown>, tiers: readonly string[]): void {
  const payload = openAIImageSizeTiersPayload(tiers)
  if (payload) {
    extra[OPENAI_IMAGE_SIZE_TIERS_EXTRA_KEY] = payload
  } else {
    delete extra[OPENAI_IMAGE_SIZE_TIERS_EXTRA_KEY]
  }
}
