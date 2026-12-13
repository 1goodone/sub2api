<template>
  <div class="space-y-4">
    <header class="flex flex-wrap items-center gap-2">
      <select
        v-if="events.length"
        class="input max-w-sm"
        aria-label="选择消费活动"
        :value="draft.id"
        :disabled="busy"
        @change="select(Number(($event.target as HTMLSelectElement).value))"
      >
        <option v-if="!draft.id" :value="0">新活动 · 尚未保存</option>
        <option v-for="item in events" :key="item.id" :value="item.id">
          #{{ item.id }} · {{ item.name }}（{{ item.enabled ? '已启用' : '已停用' }}）
        </option>
      </select>
      <button class="btn btn-secondary" :disabled="busy" @click="load(draft.id)">刷新</button>
      <button class="btn btn-secondary" :disabled="busy || !draft.id" @click="copy">复制活动</button>
      <button class="btn btn-secondary" :disabled="busy" @click="select(0)">新建消费活动</button>
    </header>
    <form class="card max-w-4xl space-y-5 p-5" @submit.prevent="save">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="text-lg font-semibold">消费达标，自动打折</h2>
        <label class="flex items-center gap-2"
          ><input type="checkbox" v-model="draft.enabled" :disabled="busy" />启用活动</label
        >
      </div>
      <p v-if="draft.id">累计发卡 {{ draft.issued }} 张 · 已减免 {{ usd(draft.saved) }}</p>
      <fieldset :disabled="draft.locked || busy" class="min-w-0 space-y-4 disabled:opacity-75">
        <div class="grid gap-3 sm:grid-cols-2">
          <label>活动名称<input v-model.trim="draft.name" required maxlength="60" class="input" /></label>
          <label
            >优惠模型 ID<input v-model.trim="draft.model" required maxlength="128" class="input"
          /></label>
        </div>
        <div class="grid gap-3 md:grid-cols-[1fr_1fr_150px]">
          <label class="min-w-0"
            >开始时间（北京时间）<input
              class="input min-w-0"
              type="datetime-local"
              step="1"
              required
              v-model="start"
          /></label>
          <label class="min-w-0"
            >结束时间（不含该秒）<input
              class="input min-w-0"
              type="datetime-local"
              step="1"
              required
              v-model="end"
          /></label>
          <label
            >每隔几天重置<input
              type="number"
              min="1"
              max="365"
              step="1"
              required
              class="input"
              v-model.number="draft.period_days"
          /></label>
        </div>
        <p class="text-gray-500">
          从开始当天算起，按北京时间零点重置。全站余额实扣累计，每期每档自动发 1 张，即刻计时，跨期仍有效。
        </p>
        <div
          v-for="(tier, i) in draft.tiers"
          :key="i"
          class="grid grid-cols-2 items-end gap-3 border-t pt-3 sm:grid-cols-[1fr_1fr_1fr_1fr_auto] dark:border-dark-700"
        >
          <label
            >满多少（$）<input
              type="number"
              required
              min="0.01"
              max="100000"
              step="0.01"
              v-model.number="tier.amount"
              class="input"
          /></label>
          <label
            >折扣（折）<input
              type="number"
              required
              min="0.1"
              max="9.9"
              step="0.1"
              v-model.number="rates[i]"
              class="input"
          /></label>
          <label
            >时长（时:分:秒）<input
              required
              maxlength="10"
              pattern="[0-9]{1,4}:[0-5][0-9]:[0-5][0-9]"
              placeholder="02:00:00"
              v-model="times[i]"
              class="input"
          /></label>
          <label
            >最高减（$）<input
              type="number"
              required
              min="0.01"
              max="100000"
              step="0.01"
              v-model.number="tier.cap"
              class="input"
          /></label>
          <button
            class="btn btn-secondary"
            type="button"
            :disabled="draft.tiers.length === 1"
            @click="remove(i)"
          >
            移除
          </button>
        </div>
        <button type="button" class="btn btn-secondary" :disabled="draft.tiers.length >= 8" @click="add">
          添加档位
        </button>
      </fieldset>
      <p class="text-gray-500">启用后规则锁定，可随时暂停，已发卡按原定时间失效。需调整规则时请复制活动。</p>
      <p v-if="error" class="text-red-500" role="alert">{{ error }}</p>
      <button type="submit" :disabled="busy" class="btn btn-primary">保存消费活动</button>
    </form>
  </div>
</template>
<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { campaignAPI, durationLabel, usd, type SpendCampaign } from '@/api/campaigns'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

const app = useAppStore()
const local = (ms: number) => new Date(ms + 8 * 3600000).toISOString().slice(0, 19)
function fresh(): SpendCampaign {
  const start = local(Date.now()).slice(0, 10) + 'T00:00:00+08:00'
  return {
    id: 0,
    version: 0,
    name: '消费达标自动打折',
    model: 'gpt-6.3-astra',
    period_days: 1,
    starts_at: start,
    ends_at: local(Date.parse(start) + 7 * 86400000) + '+08:00',
    enabled: false,
    locked: false,
    issued: 0,
    saved: 0,
    tiers: [
      { amount: 5, pay_percent: 90, seconds: 7200, cap: 0.3 },
      { amount: 20, pay_percent: 80, seconds: 21600, cap: 1.2 },
      { amount: 50, pay_percent: 70, seconds: 43200, cap: 3.5 },
    ],
  }
}
const events = ref<SpendCampaign[]>([]),
  draft = ref(fresh())
const start = ref(''),
  end = ref(''),
  times = ref<string[]>([]),
  rates = ref<number[]>([])
const busy = ref(false),
  error = ref('')
function select(id: number) {
  const item = events.value.find((x) => x.id === id)
  draft.value = item ? JSON.parse(JSON.stringify(item)) : fresh()
  start.value = local(Date.parse(draft.value.starts_at))
  end.value = local(Date.parse(draft.value.ends_at))
  times.value = draft.value.tiers.map((t) => durationLabel(t.seconds))
  rates.value = draft.value.tiers.map((t) => t.pay_percent / 10)
  error.value = ''
}
function copy() {
  draft.value = {
    ...draft.value,
    id: 0,
    version: 0,
    enabled: false,
    locked: false,
    issued: 0,
    saved: 0,
    name: draft.value.name.slice(0, 55) + ' · 副本',
  }
  error.value = ''
}
function remove(i: number) {
  draft.value.tiers.splice(i, 1)
  rates.value.splice(i, 1)
  times.value.splice(i, 1)
}
function add() {
  const last = draft.value.tiers.length - 1
  const tier = draft.value.tiers[last]
  draft.value.tiers.push({ ...tier, amount: tier.amount + 10 })
  rates.value.push(Math.max(0.1, rates.value[last] - 1))
  times.value.push(times.value[last])
}
async function load(id?: number) {
  busy.value = true
  try {
    events.value = await campaignAPI.spend()
    select(id ?? events.value[0]?.id ?? 0)
  } catch (e) {
    error.value = extractApiErrorMessage(e, '加载失败，请刷新重试')
  } finally {
    busy.value = false
  }
}
async function save() {
  if (busy.value) return
  busy.value = true
  try {
    const data = {
      ...draft.value,
      starts_at: new Date(start.value + '+08:00').toISOString(),
      ends_at: new Date(end.value + '+08:00').toISOString(),
      tiers: draft.value.tiers.map((tier, i) => {
        const [h, m, s] = times.value[i].split(':').map(Number)
        return { ...tier, pay_percent: Math.round(rates.value[i] * 10), seconds: h * 3600 + m * 60 + s }
      }),
    }
    const result = await campaignAPI.saveSpend(data)
    app.showSuccess('消费活动已保存')
    await load(result.id)
  } catch (e) {
    error.value = extractApiErrorMessage(e, '保存失败，请检查配置')
  } finally {
    busy.value = false
  }
}
select(0)
onMounted(() => load())
</script>
