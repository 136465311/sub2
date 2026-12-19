import { describe, expect, it } from 'vitest'
import { formatImageBillingSize, formatImageOutputSize, formatImageSizeBreakdown } from '../imageUsage'

const t = (key: string) => key
const row = {
  image_size: '8K', image_input_size: '8K', image_output_size: '8192x8192',
  image_size_source: 'output', image_size_breakdown: { '8K': 2, '4K': 1 }
}

describe('8K image usage display', () => {
  it('recognizes 8K as a current billing tier and preserves actual output dimensions', () => {
    expect(formatImageBillingSize(row, t)).toBe('8K')
    expect(formatImageOutputSize(row)).toBe('8192x8192')
  })
  it('includes 8K counts in canonical order without dropping older tiers', () => {
    expect(formatImageSizeBreakdown(row)).toBe('4K x 1, 8K x 2')
    expect(formatImageSizeBreakdown({ ...row, image_size_breakdown: { '1K': 1, '2K': 2, '4K': 3 } })).toBe('1K x 1, 2K x 2, 4K x 3')
  })
  it('still marks unknown historical values instead of claiming native 8K', () => {
    expect(formatImageBillingSize({ ...row, image_size: 'unknown' }, t)).toContain('usage.imageSizeLegacyUnstandardized')
  })
})
