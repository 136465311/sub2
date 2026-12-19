import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import OpenAIImageSizeTiersField from '../OpenAIImageSizeTiersField.vue'
import {
  applyOpenAIImageSizeTiersToExtra,
  openAIImageSizeTiersPayload,
  readOpenAIImageSizeTiers
} from '../openaiImageSizeTiers'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key })
  }
})

describe('openaiImageSizeTiers helpers', () => {
  it('keeps missing settings on the legacy tiers without enabling 8K', () => {
    expect(readOpenAIImageSizeTiers(undefined)).toEqual(['1K', '2K', '4K'])
    expect(readOpenAIImageSizeTiers({ openai_image_size_tiers: [] })).toEqual(['1K', '2K', '4K'])
    expect(readOpenAIImageSizeTiers({ openai_image_size_tiers: ['unknown'] })).toEqual(['1K', '2K', '4K'])
  })

  it('reads restricted tiers in canonical order', () => {
    expect(readOpenAIImageSizeTiers({ openai_image_size_tiers: ['4k', ' 1K'] })).toEqual(['1K', '4K'])
  })

  it('omits the legacy default but persists every explicit 8K selection', () => {
    expect(openAIImageSizeTiersPayload(['4K', '1K', '2K'])).toBeNull()
    expect(openAIImageSizeTiersPayload(['2K', '1K'])).toEqual(['1K', '2K'])
    expect(openAIImageSizeTiersPayload(['8K'])).toEqual(['8K'])
    expect(openAIImageSizeTiersPayload(['8K', '4K', '2K', '1K'])).toEqual(['1K', '2K', '4K', '8K'])
    expect(readOpenAIImageSizeTiers({ openai_image_size_tiers: [' 8k '] })).toEqual(['8K'])

    const extra: Record<string, unknown> = { openai_image_size_tiers: ['4K'] }
    applyOpenAIImageSizeTiersToExtra(extra, ['1K', '2K', '4K'])
    expect(extra).not.toHaveProperty('openai_image_size_tiers')
    applyOpenAIImageSizeTiersToExtra(extra, ['4K'])
    expect(extra.openai_image_size_tiers).toEqual(['4K'])
    applyOpenAIImageSizeTiersToExtra(extra, ['1K', '2K', '4K', '8K'])
    expect(extra.openai_image_size_tiers).toEqual(['1K', '2K', '4K', '8K'])
  })
})

describe('OpenAIImageSizeTiersField', () => {
  it('does not select 8K by default and allows explicitly enabling it', async () => {
    const wrapper = mount(OpenAIImageSizeTiersField)
    const checkbox = wrapper.get<HTMLInputElement>('[data-testid="openai-image-size-tier-8K"]')
    expect(checkbox.element.checked).toBe(false)
    await checkbox.setValue(true)
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual([['1K', '2K', '4K', '8K']])
    wrapper.unmount()
  })

  it('toggles tiers and keeps at least one selected', async () => {
    const wrapper = mount(OpenAIImageSizeTiersField, {
      props: {
        modelValue: ['1K', '2K', '4K'],
        'onUpdate:modelValue': (value: string[]) => wrapper.setProps({ modelValue: value as never })
      }
    })

    await wrapper.get('[data-testid="openai-image-size-tier-4K"]').setValue(false)
    expect(wrapper.props('modelValue')).toEqual(['1K', '2K'])
    await wrapper.get('[data-testid="openai-image-size-tier-1K"]').setValue(false)
    expect(wrapper.props('modelValue')).toEqual(['2K'])

    const last = wrapper.get('[data-testid="openai-image-size-tier-2K"]')
    await last.setValue(false)
    expect((last.element as HTMLInputElement).checked).toBe(true)
    expect(wrapper.props('modelValue')).toEqual(['2K'])

    await wrapper.get('[data-testid="openai-image-size-tier-4K"]').setValue(true)
    expect(wrapper.props('modelValue')).toEqual(['2K', '4K'])
  })
})
