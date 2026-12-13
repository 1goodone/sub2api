<template>
  <div class="grid items-start gap-5 lg:grid-cols-5">
    <form class="card min-w-0 space-y-4 p-5 lg:col-span-3" @submit.prevent="submit">
      <div>
        <h2 class="text-lg font-semibold">直接发送到卡包</h2>
        <p class="mt-1 text-xs text-gray-500">无需参加活动，发卡后由收卡人自行激活。</p>
      </div>
      <fieldset :disabled="busy || sending || !!key" class="min-w-0 space-y-4">
        <div class="space-y-2">
          <label for="recipient" class="font-medium">收卡用户</label>
          <div
            v-if="receiver"
            class="flex items-center justify-between gap-3 rounded-lg bg-primary-50 p-3 dark:bg-dark-700"
          >
            <span class="min-w-0 break-all">{{ receiver.email }} · #{{ receiver.id }}</span>
            <button type="button" class="shrink-0 text-primary-600" @click="resetReceiver">更换</button>
          </div>
          <template v-else>
            <input
              id="recipient"
              v-model.trim="query"
              class="input"
              autocomplete="off"
              maxlength="128"
              placeholder="输入 UID 或邮箱关键词搜索"
              @keydown.enter.prevent
            />
            <p v-if="status" role="status" class="text-xs text-gray-500">{{ status }}</p>
            <div
              v-if="options.length"
              class="max-h-48 divide-y overflow-y-auto rounded-lg border dark:divide-dark-700 dark:border-dark-700"
            >
              <button
                v-for="u in options"
                :key="u.id"
                type="button"
                class="flex w-full items-center justify-between gap-2 p-3 text-left hover:bg-primary-50 dark:hover:bg-dark-700"
                @click="receiver = u"
              >
                <span class="min-w-0 break-all">{{ u.email }}</span
                ><span class="shrink-0 text-gray-500">#{{ u.id }}</span>
              </button>
            </div>
          </template>
        </div>
        <label class="block"
          >选择卡片
          <select class="input" v-model="choice" @change="choose">
            <option value="">自定义卡片</option>
            <option value="default">Astra 半价卡 · 24 小时</option>
            <optgroup v-if="data.events.length" label="套用活动卡片（可修改）">
              <option v-for="item in data.events" :value="String(item.id)" :key="item.id">
                {{ item.rules.name }} · {{ item.rules.model }} · {{ item.rules.pay_percent / 10 }} 折
              </option>
            </optgroup>
          </select>
        </label>
        <div @input="choice = ''"><CardFields v-model="spec" /></div>
        <label class="block"
          >发放张数<input v-model.number="qty" type="number" min="1" max="5" required class="input"
        /></label>
        <label class="block"
          >发放原因（用户可见）<input
            v-model.trim="note"
            class="input"
            placeholder="例如：开发者体验"
            maxlength="100"
            required
        /></label>
      </fieldset>
      <section v-if="key && receiver" class="space-y-1 rounded-lg bg-primary-50 p-4 dark:bg-dark-700">
        <p class="break-all font-semibold">
          确认发送 {{ qty }} 张给 {{ receiver.email }}（#{{ receiver.id }}）？
        </p>
        <p class="break-all">
          {{ spec.model }} · {{ spec.pay_percent / 10 }} 折 · 每张 {{ spec.hours }} 小时
        </p>
        <p>{{ validity }} · {{ limit }}</p>
      </section>
      <p v-if="error" role="alert" class="text-red-500">{{ error }}</p>
      <div class="flex gap-2">
        <button type="submit" class="btn btn-primary grow" :disabled="busy || sending || !receiver || !note">
          {{ key ? '确认发卡' : '核对发卡信息' }}
        </button>
        <button v-if="key" type="button" class="btn btn-secondary" :disabled="sending" @click="key = ''">
          返回修改
        </button>
      </div>
    </form>
    <aside class="min-w-0 space-y-4 lg:col-span-2">
      <section class="card space-y-3 p-4">
        <h2 class="font-semibold">卡片预览</h2>
        <ModelTicket :spec="spec" :validity="validity" />
        <p>{{ qty || 0 }} 张 · {{ limit }}</p>
      </section>
      <section class="card space-y-3 p-4">
        <h2 class="font-semibold">手动发卡 · {{ data.manual_total }} 张</h2>
        <p class="text-xs text-gray-500">含历史活动手动发卡，累计已减 {{ usd(data.manual_saved) }}</p>
        <p v-if="!data.manual.length" class="text-gray-500">暂无发卡记录</p>
        <div
          v-for="card in data.manual"
          :key="card.id"
          class="space-y-1 break-words border-t pt-3 dark:border-dark-700"
        >
          <div class="flex flex-wrap justify-between gap-2">
            <strong>#{{ card.user_id }} · {{ card.pay_percent / 10 }} 折 · {{ card.hours }} 小时</strong>
            <button
              v-if="card.manual_spec"
              class="text-primary-600"
              :disabled="busy || !!key"
              @click="reuse(card.manual_spec)"
            >
              复用卡片
            </button>
          </div>
          <p class="break-all">{{ card.model }} · {{ card.note }} · 已减 {{ usd(card.used) }}</p>
          <small class="text-gray-500">{{ dateTime(card.issued_at) }} · 操作员 #{{ card.issuer_id }}</small>
        </div>
      </section>
    </aside>
  </div>
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { campaignAPI, dateTime, usd, type CampaignAdmin, type CardTerms } from '@/api/campaigns'
import { getById, list } from '@/api/admin/users'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import CardFields from './CardFields.vue'
import ModelTicket from './ModelTicket.vue'

const props = defineProps<{ data: CampaignAdmin; busy: boolean }>()
const emit = defineEmits<{ granted: [] }>()
const app = useAppStore()
const preset: CardTerms = { model: 'gpt-6.3-astra', pay_percent: 50, hours: 24, cap: 5, days: 30 }
const choice = ref('default'),
  spec = ref<CardTerms>({ ...preset }),
  qty = ref(1),
  note = ref(''),
  key = ref(''),
  sending = ref(false),
  error = ref('')
const validity = computed(() =>
  spec.value.days
    ? '领卡后 ' + spec.value.days + ' 天内激活'
    : spec.value.valid_from + ' 至 ' + spec.value.valid_to + ' 激活',
)
const limit = computed(() => (spec.value.cap ? '合计减免上限 ' + usd(spec.value.cap * qty.value) : '不限额'))
function copyTerms({ model, pay_percent, hours, cap, days, valid_from, valid_to }: CardTerms): CardTerms {
  return { model, pay_percent, hours, cap: cap ?? 0, days, valid_from, valid_to }
}
function choose() {
  const chosen = props.data.events.find((a) => String(a.id) === choice.value)
  if (chosen) spec.value = copyTerms(chosen.rules)
  else if (choice.value === 'default') spec.value = { ...preset }
}
function reuse(card: CardTerms) {
  spec.value = copyTerms(card)
  choice.value = ''
  app.showSuccess('已套用卡片，可继续修改')
}
type Recipient = { id: number; email: string }
const receiver = ref<Recipient>(),
  query = ref(''),
  options = ref<Recipient[]>([]),
  status = ref('')
function resetReceiver() {
  receiver.value = undefined
  query.value = ''
  options.value = []
}
watch(query, (term, _, cleanup) => {
  options.value = []
  status.value = ''
  if (!term) return
  const uid = /^\d+$/.test(term) ? Number(term) : null
  if (uid !== null && (!Number.isSafeInteger(uid) || uid < 1)) {
    status.value = '请输入有效 UID'
    return
  }
  if (uid === null && term.length < 2) {
    status.value = '请输入至少两个字符'
    return
  }
  const controller = new AbortController()
  status.value = '正在搜索…'
  const timer = window.setTimeout(async () => {
    try {
      const users =
        uid === null
          ? (
              await list(
                1,
                20,
                { search: term, status: 'active', include_subscriptions: false },
                { signal: controller.signal },
              )
            ).items
          : [await getById(uid)]
      if (controller.signal.aborted) return
      options.value = users
        .filter(
          (u) =>
            u.status === 'active' &&
            (uid === null ? u.email?.toLowerCase().includes(term.toLowerCase()) : u.id === uid),
        )
        .map(({ id, email }) => ({ id, email }))
      status.value = options.value.length ? '请选择收卡用户' : '没有找到匹配的可用账号'
    } catch (e) {
      if (!controller.signal.aborted) status.value = extractApiErrorMessage(e, '搜索失败，请检查 UID 或邮箱')
    }
  }, 300)
  cleanup(() => {
    clearTimeout(timer)
    controller.abort()
  })
})
async function submit() {
  if (!receiver.value || sending.value || props.busy || !note.value) return
  error.value = ''
  if (!key.value) {
    key.value = Array.from(crypto.getRandomValues(new Uint8Array(16)), (v) =>
      v.toString(16).padStart(2, '0'),
    ).join('')
    return
  }
  sending.value = true
  try {
    await campaignAPI.grant(
      { user_id: receiver.value.id, count: qty.value, note: note.value, card: spec.value },
      key.value,
    )
    app.showSuccess('已向 ' + receiver.value.email + ' 发放 ' + qty.value + ' 张卡')
    key.value = ''
    resetReceiver()
    qty.value = 1
    note.value = ''
    emit('granted')
  } catch (e) {
    error.value = extractApiErrorMessage(e, '发卡失败，请重试')
  } finally {
    sending.value = false
  }
}
</script>
