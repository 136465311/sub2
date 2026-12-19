import { defineComponent, h } from "vue";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { AdminGroup } from "@/types";
import GroupsView from "@/views/admin/GroupsView.vue";

const {
  listGroups,
  getModelAllowlistCandidates,
  getUsageSummary,
  getCapacitySummary,
  getLiveCapability,
  createGroup,
  updateGroup,
} = vi.hoisted(() => ({
  listGroups: vi.fn(),
  getModelAllowlistCandidates: vi.fn(),
  getUsageSummary: vi.fn(),
  getCapacitySummary: vi.fn(),
  getLiveCapability: vi.fn(),
  createGroup: vi.fn(),
  updateGroup: vi.fn(),
}));

vi.mock("@/api/admin", () => ({
  adminAPI: {
    groups: {
      list: listGroups,
      getAll: vi.fn(),
      getModelAllowlistCandidates,
      getUsageSummary,
      getCapacitySummary,
      getLiveCapability,
      create: createGroup,
      update: updateGroup,
      delete: vi.fn(),
      duplicate: vi.fn(),
      updateSortOrder: vi.fn(),
    },
    accounts: {
      list: vi.fn(),
      getById: vi.fn(),
    },
  },
}));

vi.mock("@/stores/app", () => ({
  useAppStore: () => ({
    showError: vi.fn(),
    showSuccess: vi.fn(),
  }),
}));

vi.mock("@/stores/onboarding", () => ({
  useOnboardingStore: () => ({
    isCurrentStep: vi.fn(() => false),
    nextStep: vi.fn(),
  }),
}));

vi.mock("vue-i18n", async () => {
  const actual = await vi.importActual<typeof import("vue-i18n")>("vue-i18n");
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  };
});

const sourceGroup = {
  id: 42,
  name: "OpenAI",
  description: null,
  platform: "openai",
  rate_multiplier: 1,
  rpm_limit: 0,
  is_exclusive: false,
  status: "active",
  subscription_type: "standard",
  daily_limit_usd: null,
  weekly_limit_usd: null,
  monthly_limit_usd: null,
  long_context_pricing_enabled: true,
  force_openai_fast: false,
  force_openai_ultrafast: false,
  free_openai_fast: false,
  model_pricing: [],
  profit_control_enabled: false,
  profit_min_margin: 0,
  profit_safety_buffer: 0,
  allow_image_generation: false,
  allow_batch_image_generation: false,
  image_rate_independent: false,
  image_rate_multiplier: 1,
  batch_image_discount_multiplier: 0.5,
  batch_image_hold_multiplier: 0.6,
  image_price_1k: null,
  image_price_2k: null,
  image_price_4k: null,
  video_rate_independent: false,
  video_rate_multiplier: 1,
  video_price_480p: null,
  video_price_720p: null,
  video_price_1080p: null,
  web_search_price_per_call: null,
  search_price_per_1k: null,
  audio_realtime_price_per_min: null,
  audio_tts_price_per_million_chars: null,
  audio_stt_price_per_hour: null,
  peak_rate_enabled: false,
  peak_start: "",
  peak_end: "",
  peak_rate_multiplier: 1,
  claude_code_only: false,
  fallback_group_id: null,
  fallback_group_id_on_invalid_request: null,
  allow_messages_dispatch: false,
  allow_live: false,
  require_oauth_only: false,
  require_privacy_set: false,
  created_at: "2026-09-05T00:00:00Z",
  updated_at: "2026-09-05T00:00:00Z",
  model_routing: null,
  model_routing_enabled: false,
  mcp_xml_inject: true,
  supported_model_scopes: [],
  account_count: 1,
  active_account_count: 1,
  rate_limited_account_count: 0,
  models_list_config: undefined,
  codex_models_manifest_config: {
    enabled: false,
    account_ids: [],
    fallback_to_scheduler: false,
  },
  sort_order: 10,
} satisfies AdminGroup;

const AppLayoutStub = defineComponent({
  template: "<main><slot /></main>",
});

const TablePageLayoutStub = defineComponent({
  template: '<section><slot name="filters" /><slot name="table" /><slot name="pagination" /></section>',
});

const DataTableStub = defineComponent({
  props: {
    data: { type: Array, default: () => [] },
  },
  template: '<div><div v-if="data.length"><slot name="cell-actions" :row="data[0]" /></div></div>',
});

const BaseDialogStub = defineComponent({
  props: {
    show: { type: Boolean, default: false },
  },
  template: '<div v-if="show"><slot /><slot name="footer" /></div>',
});

// 表单提交前会调用这些子组件的 validate()，自动桩不提供该方法。
const ValidatingFieldStub = defineComponent({
  setup(_, { expose }) {
    expose({ validate: () => true, resetValidation: () => undefined });
    return () => h("div");
  },
});

const mountView = () =>
  mount(GroupsView, {
    global: {
      plugins: [createPinia()],
      stubs: {
        AppLayout: AppLayoutStub,
        TablePageLayout: TablePageLayoutStub,
        DataTable: DataTableStub,
        Pagination: true,
        BaseDialog: BaseDialogStub,
        ConfirmDialog: true,
        EmptyState: true,
        Select: true,
        PlatformIcon: true,
        Icon: true,
        GroupCapacityBadge: true,
        GroupRateMultipliersModal: true,
        GroupRPMOverridesModal: true,
        ReasoningEffortPolicyFields: ValidatingFieldStub,
        CodexManifestAccountsField: ValidatingFieldStub,
        PricingEntryCard: true,
        VueDraggable: true,
      },
    },
  });

const openEditDialog = async (group: AdminGroup) => {
  listGroups.mockResolvedValue({
    items: [group],
    total: 1,
    page: 1,
    page_size: 20,
    pages: 1,
  });
  const wrapper = mountView();
  await flushPromises();
  const editButton = wrapper
    .findAll("button")
    .find((button) => button.text().includes("common.edit"));
  expect(editButton).toBeTruthy();
  await editButton!.trigger("click");
  await flushPromises();
  return wrapper;
};


describe('GroupsView 8K image pricing', () => {
  beforeEach(() => {
    localStorage.clear();
    for (const fn of [listGroups, getModelAllowlistCandidates, getUsageSummary, getCapacitySummary, getLiveCapability, createGroup, updateGroup]) fn.mockReset();
    getModelAllowlistCandidates.mockResolvedValue([]);
    getUsageSummary.mockResolvedValue([]);
    getCapacitySummary.mockResolvedValue([]);
    getLiveCapability.mockResolvedValue({ supported: false });
    createGroup.mockResolvedValue({});
    updateGroup.mockResolvedValue({});
  });

  it('creates a group with an independent 8K price and resets the price on the next create', async () => {
    listGroups.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20, pages: 0 });
    const wrapper = mountView();
    await flushPromises();
    const open = async () => {
      await wrapper.findAll('button').find(button => button.text() === 'admin.groups.createGroup')!.trigger('click');
      await flushPromises();
      await wrapper.getComponent('[data-tour="group-form-platform"]').vm.$emit('update:modelValue', 'gemini');
      await flushPromises();
    };
    await open();
    await wrapper.get('[data-tour="group-form-name"]').setValue('8K group');
    await wrapper.get('[data-testid="create-image-price-8k"]').setValue('0.9');
    await wrapper.get('#create-group-form').trigger('submit');
    await flushPromises();
    expect(createGroup).toHaveBeenCalledWith(expect.objectContaining({ image_price_8k: 0.9 }));
    await open();
    expect(wrapper.get<HTMLInputElement>('[data-testid="create-image-price-8k"]').element.value).toBe('');
    wrapper.unmount();
  });

  it('loads, previews and saves the independent 8K price without changing the 4K price', async () => {
    const wrapper = await openEditDialog({ ...sourceGroup, platform: 'gemini', image_price_4k: 0.2, image_price_8k: 0.9 });
    expect(wrapper.get<HTMLInputElement>('[data-testid="edit-image-price-8k"]').element.value).toBe('0.9');
    expect(wrapper.text()).toContain('8K');
    expect(wrapper.text()).toContain('$0.9');
    await wrapper.get('[data-testid="edit-image-price-8k"]').setValue('1.25');
    expect(wrapper.text()).toContain('$1.25');
    await wrapper.get('#edit-group-form').trigger('submit');
    await flushPromises();
    expect(updateGroup).toHaveBeenCalledWith(42, expect.objectContaining({ image_price_8k: 1.25, image_price_4k: 0.2 }));
    wrapper.unmount();
  });

  it('clears an existing 8K price through the same negative-sentinel contract as the legacy prices', async () => {
    const wrapper = await openEditDialog({ ...sourceGroup, platform: 'gemini', image_price_8k: 0.9 });
    await wrapper.get('[data-testid="edit-image-price-8k"]').setValue('');
    await wrapper.get('#edit-group-form').trigger('submit');
    await flushPromises();
    expect(updateGroup).toHaveBeenCalledWith(42, expect.objectContaining({ image_price_8k: -1 }));
    wrapper.unmount();
  });

  it('opens older groups without a configured 8K price and previews the dedicated server default', async () => {
    const wrapper = await openEditDialog({ ...sourceGroup, platform: 'gemini' });
    expect(wrapper.get<HTMLInputElement>('[data-testid="edit-image-price-8k"]').element.value).toBe('');
    expect(wrapper.get('[data-testid="edit-image-price-8k"]').attributes('placeholder')).toBe('0.3402');
    expect(wrapper.text()).toContain('$0.3402');
    wrapper.unmount();
  });
});
