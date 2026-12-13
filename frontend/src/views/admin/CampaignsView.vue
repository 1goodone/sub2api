<template>
  <AppLayout>
    <main class="mx-auto max-w-6xl space-y-5 text-sm text-gray-900 dark:text-gray-100">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <h1 class="text-2xl font-semibold">活动管理</h1>
        <div class="flex flex-wrap items-center gap-2">
          <button class="btn btn-secondary" :disabled="busy" @click="load(id)">刷新</button>
          <button class="btn btn-secondary" :disabled="busy || !selected" @click="create(true)">
            复制活动
          </button>
          <button class="btn btn-primary" :disabled="busy" @click="create(false)">新建活动</button>
        </div>
      </header>
      <select
        v-if="data.events.length"
        :value="id"
        class="input max-w-md"
        :disabled="busy"
        aria-label="活动选择"
        @change="load(Number(($event.target as HTMLSelectElement).value))"
      >
        <option v-if="!id" :value="0">新活动 · 尚未保存</option>
        <option v-for="a in data.events" :key="a.id" :value="a.id">
          #{{ a.id }} · {{ a.rules.name }}（{{ a.enabled ? '已启用' : '未启用' }}）
        </option>
      </select>
      <nav class="flex flex-wrap gap-4 border-b dark:border-dark-700">
        <button
          v-for="(label, i) in ['活动配置', '入群核验', '直接发卡', '按码核算']"
          :key="i"
          :disabled="busy || (!id && i > 0)"
          :aria-pressed="tab === i"
          class="border-b-2 pb-3 font-medium disabled:opacity-50"
          :class="tab === i ? 'border-primary-500 text-primary-600' : 'border-transparent'"
          @click="switchTab(i)"
        >
          {{ label }} {{ i === 1 ? '(' + (id ? data.pending : 0) + ')' : '' }}
        </button>
      </nav>
      <p v-if="error" role="alert" class="text-red-500">{{ error }}</p>
      <div v-if="id && tab > 0" class="flex flex-wrap items-center justify-between gap-3">
        <form v-if="tab !== 2" class="flex min-w-0 gap-2" @submit.prevent="queryPage(1, search)">
          <input
            v-model.trim="search"
            maxlength="64"
            class="input min-w-0"
            :placeholder="tab === 3 && !details ? '搜索邀请人 UID 或活动码' : '搜索用户 UID 或活动码'"
            aria-label="搜索 UID 或活动码"
          />
          <button :disabled="busy" class="btn btn-secondary shrink-0">搜索</button>
          <button
            v-if="keyword"
            type="button"
            class="btn btn-secondary shrink-0"
            :disabled="busy"
            @click="queryPage(1, '')"
          >
            清除
          </button>
        </form>
        <div v-if="total > data.page_size || page > 1" class="flex items-center gap-2">
          <span>共 {{ total }} 条 · 第 {{ page }} 页</span>
          <button class="btn btn-secondary" :disabled="busy || page <= 1" @click="queryPage(page - 1)">
            上一页
          </button>
          <button
            class="btn btn-secondary"
            :disabled="busy || page * data.page_size >= total"
            @click="queryPage(page + 1)"
          >
            下一页
          </button>
        </div>
      </div>
      <CampaignEditor v-if="tab === 0" v-model="draft" :busy="busy" @save="save" />
      <div v-else-if="selected && tab === 1" class="grid items-start gap-5 md:grid-cols-5">
        <section class="card space-y-3 p-4 md:col-span-2">
          <h2 class="font-semibold">待核验 · {{ data.pending }}</h2>
          <button
            v-for="m in data.members"
            :disabled="busy"
            :key="m.id"
            class="block w-full rounded-lg border p-3 text-left dark:border-dark-600"
            :class="review?.id === m.id ? 'border-primary-500 bg-primary-50 dark:bg-dark-700' : ''"
            @click="focus = m.id"
          >
            <strong>#{{ m.user_id }}</strong> {{ m.qq_mask }}<br />{{ m.code }} · ¥{{ m.paid }}
          </button>
          <p v-if="!data.members.length">没有匹配的待核验申请</p>
        </section>
        <section v-if="review" class="card space-y-4 p-5 md:col-span-3">
          <h2 class="font-semibold">受邀用户 #{{ review.user_id }} · QQ {{ review.qq_mask }}</h2>
          <p>邀请人 #{{ review.owner_id }} · {{ review.code }} · 已实付 ¥{{ review.paid }}</p>
          <p v-if="!selected.enabled" class="text-orange-600">活动已停用，重新启用后可继续核验。</p>
          <p v-else-if="review.duplicate" class="text-orange-600">QQ 号已关联其他通过记录，请退回。</p>
          <p v-else-if="review.paid < selected.rules.payment" class="text-orange-600">
            当前实付不足，请检查退款情况。
          </p>
          <form v-else class="space-y-3" @submit.prevent="decide(true)">
            <p class="rounded-lg bg-primary-50 p-3 dark:bg-dark-700">
              通过后预计第 {{ next }} 人达标，{{ reward ? '发放或恢复 ' + reward + ' 张卡' : '仅增加进度' }}。
            </p>
            <label class="block"
              >群成员 QQ（群号 {{ selected.rules.group }}）<input
                v-model.trim="qq"
                class="input"
                autocomplete="off"
                inputmode="numeric"
                pattern="[1-9][0-9]{4,11}"
                required
            /></label>
            <label class="block"
              >申请人私信提供的核验码<input
                v-model.trim="pin"
                class="input"
                maxlength="8"
                autocomplete="off"
                required
            /></label>
            <label class="block"
              ><input type="checkbox" v-model="checked" required /> 已在群成员列表中确认本人</label
            >
            <button class="btn btn-primary" :disabled="busy || !checked">核验通过</button>
          </form>
          <form
            class="flex flex-wrap gap-2 border-t pt-4 dark:border-dark-700"
            @submit.prevent="decide(false)"
          >
            <input
              v-model.trim="reason"
              class="input min-w-0 flex-1"
              required
              maxlength="120"
              aria-label="退回原因"
              placeholder="退回原因（用户可见）"
            />
            <button class="btn btn-secondary" :disabled="busy || !reason">退回补正</button>
          </form>
        </section>
      </div>
      <div v-else-if="selected && tab === 2" class="grid items-start gap-4 md:grid-cols-2">
        <form class="card space-y-4 p-5" @submit.prevent="grant">
          <h2 class="text-lg font-semibold">直接发送到卡包</h2>
          <fieldset class="space-y-3" :disabled="busy || !!receiver">
            <label class="block"
              >收卡用户 UID<input v-model.number="uid" class="input" type="number" min="1" required
            /></label>
            <label class="block"
              >发放张数<input v-model.number="qty" class="input" type="number" min="1" max="5" required
            /></label>
            <label class="block"
              >发放原因（用户可见）<input
                v-model.trim="note"
                class="input"
                required
                maxlength="100"
                placeholder="例如：开发者体验"
            /></label>
          </fieldset>
          <p>使用当前已保存的活动模板，独立发放，不增加邀请业绩。</p>
          <div v-if="receiver" class="break-words rounded-lg bg-primary-50 p-3 dark:bg-dark-700">
            确认发送 {{ qty }} 张给 {{ receiver }}（#{{ uid }}）？
          </div>
          <button class="btn btn-primary" :disabled="busy">
            {{ receiver ? '确认发卡' : '核对收卡用户' }}
          </button>
          <button
            v-if="receiver"
            type="button"
            class="btn btn-secondary ml-2"
            :disabled="busy"
            @click="receiver = ''"
          >
            取消
          </button>
        </form>
        <aside class="card min-w-0 space-y-4 p-5">
          <ModelTicket
            :spec="selected.rules"
            :validity="
              selected.rules.days
                ? '领卡后 ' + selected.rules.days + ' 天内激活'
                : selected.rules.valid_from + ' 至 ' + selected.rules.valid_to
            "
          />
          <p>合计减免{{ selected.rules.cap ? '上限 ' + usd(selected.rules.cap * qty) : '不限额' }}</p>
          <h2 class="font-semibold">手动发卡 · {{ data.manual_total }} 张</h2>
          <div v-for="c in data.manual" :key="c.id" class="break-words border-t pt-2 dark:border-dark-700">
            #{{ c.user_id }} · {{ c.model }} · {{ c.note }} · 已减 {{ usd(c.used) }}<br /><small
              >{{ dateTime(c.issued_at) }} · 操作员 #{{ c.issuer_id }}</small
            >
          </div>
        </aside>
      </div>
      <section v-else-if="selected" class="card space-y-4 p-4">
        <button v-if="details" class="btn btn-secondary" :disabled="busy" @click="showCodes">
          ← 返回活动码列表
        </button>
        <button v-else class="btn btn-secondary" :disabled="busy" @click="showEntries('')">
          查看全部填码明细
        </button>
        <template v-if="!details">
          <div class="overflow-x-auto">
            <table class="w-full whitespace-nowrap text-left">
              <thead>
                <tr>
                  <th>活动码</th>
                  <th>邀请人</th>
                  <th>填码</th>
                  <th>达标</th>
                  <th>达标实付</th>
                  <th>有效发卡</th>
                  <th>累计激活</th>
                  <th>实际减免</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="c in data.codes" :key="c.code">
                  <td>
                    <button
                      :disabled="busy"
                      class="font-mono text-primary-600 underline"
                      @click="showEntries(c.code)"
                    >
                      {{ c.code }}
                    </button>
                  </td>
                  <td>#{{ c.owner_id }}</td>
                  <td>{{ c.bound }}</td>
                  <td>{{ c.qualified }}</td>
                  <td>¥{{ c.paid }}</td>
                  <td>{{ c.issued }}</td>
                  <td>{{ c.activated }}</td>
                  <td>{{ usd(c.saved) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p>
            活动达标实付仅计算当前达标的好友，不含手动发卡。手动发放 {{ data.manual_total }} 张，已减
            {{ usd(data.manual_saved) }}。
          </p>
          <p v-if="!data.codes.length">暂无匹配的活动码</p>
        </template>
        <template v-else>
          <h2 class="font-semibold">{{ filter || '全部活动码' }} · 填码明细</h2>
          <div
            v-for="m in data.members"
            :key="m.id"
            class="flex flex-wrap justify-between gap-2 border-t pt-2 dark:border-dark-700"
          >
            <span>用户 #{{ m.user_id }} · {{ m.code }} · {{ dateTime(m.bound_at) }}</span
            ><span
              >¥{{ m.paid }} · {{ stage(m) }} {{ m.reviewed_by ? ' · 操作员 #' + m.reviewed_by : '' }}</span
            >
          </div>
          <p v-if="!data.members.length">暂无填码记录</p>
        </template>
      </section>
    </main>
  </AppLayout>
</template>
<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import CampaignEditor from '@/components/campaigns/CampaignEditor.vue'
import ModelTicket from '@/components/campaigns/ModelTicket.vue'
import { campaignAPI, usd, dateTime, stage, type Campaign, emptyCampaignAdmin } from '@/api/campaigns'
import { getById } from '@/api/admin/users'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

const app = useAppStore()
const today = (d: number) => new Date(Date.now() + 8 * 3600000 + 86400000 * d).toISOString().slice(0, 10)
function fresh(): Campaign {
  return {
    id: 0,
    version: 0,
    enabled: false,
    rules: {
      name: 'Astra 好友邀请计划',
      model: 'gpt-6.3-astra',
      pay_percent: 50,
      hours: 24,
      cap: 5,
      days: 30,
      payment: 60,
      qq: true,
      group: '',
      start: today(0),
      end: today(30),
      tiers: [
        { people: 1, cards: 1 },
        { people: 5, cards: 3 },
      ],
    },
  }
}
const data = ref(emptyCampaignAdmin())
const id = ref(0),
  tab = ref(0),
  draft = ref(fresh()),
  busy = ref(false),
  error = ref('')
const selected = computed(() => data.value.events.find((a) => a.id === id.value))
const filter = ref(''),
  search = ref(''),
  focus = ref(0)
const keyword = ref('')
const page = ref(1)
const details = ref(false)
const total = computed(() => (tab.value === 2 ? data.value.manual_total : data.value.total))
const review = computed(() => data.value.members.find((m) => m.id === focus.value) || data.value.members[0])
const next = computed(() => (review.value?.qualified_count ?? 0) + 1)
const reward = computed(() => selected.value?.rules.tiers.find((t) => t.people === next.value)?.cards || 0)
const pin = ref(''),
  qq = ref(''),
  checked = ref(false),
  reason = ref('')
watch(review, () => {
  pin.value = ''
  qq.value = ''
  checked.value = false
  reason.value = ''
})
const uid = ref<number>(),
  qty = ref(1),
  note = ref(''),
  receiver = ref('')
let key = ''
const clone = (v: Campaign): Campaign => JSON.parse(JSON.stringify(v))
function create(copy: boolean) {
  const a = copy && selected.value ? clone(selected.value) : fresh()
  if (copy) a.rules.name = a.rules.name.slice(0, 50) + ' · 副本'
  draft.value = { ...a, id: 0, version: 0, enabled: false, locked: false }
  id.value = 0
  tab.value = 0
  page.value = 1
  details.value = false
  keyword.value = filter.value = search.value = ''
  error.value = ''
  receiver.value = ''
}
async function run(work: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await work()
  } catch (e) {
    error.value = extractApiErrorMessage(e, '操作失败，请刷新重试')
    app.showError(error.value)
  } finally {
    busy.value = false
  }
}
const views = ['config', 'review', 'manual', 'codes']
type PageRequest = {
  tab?: number
  page?: number
  term?: string
  detailCode?: string
  refreshDraft?: boolean
}
async function sync(cid: number, options: PageRequest = {}) {
  const target = options.tab ?? tab.value
  const reset = options.tab !== undefined || cid !== id.value
  const current = options.page ?? (reset ? 1 : page.value)
  const term = options.term ?? (reset ? '' : keyword.value)
  const code = options.detailCode ?? (!reset && details.value ? filter.value : undefined)
  const view = code !== undefined ? 'members' : views[target]
  const result = await campaignAPI.admin(cid, view, current, term, code ?? '')
  const changed =
    cid !== id.value || selected.value?.version !== result.events.find((a) => a.id === cid)?.version
  if (changed || target !== tab.value) receiver.value = ''
  if (cid !== id.value) {
    uid.value = undefined
    note.value = ''
    qty.value = 1
  }
  data.value = result
  tab.value = target
  page.value = current
  keyword.value = search.value = term
  details.value = code !== undefined
  filter.value = code ?? ''
  id.value = cid || result.events[0]?.id || 0
  if (selected.value && (changed || options.refreshDraft)) draft.value = clone(selected.value)
}
const load = (cid: number) => run(() => sync(cid, { refreshDraft: true }))
function switchTab(target: number) {
  if (target !== tab.value) return run(() => sync(id.value, { tab: target }))
}
const queryPage = (page: number, term = keyword.value) => run(() => sync(id.value, { page, term }))
let previous = { page: 1, term: '' }
function showEntries(code: string) {
  previous = { page: page.value, term: keyword.value }
  return run(() => sync(id.value, { tab: 3, detailCode: code }))
}
const showCodes = () => run(() => sync(id.value, { tab: 3, ...previous }))
const save = (a: Campaign) =>
  run(async () => {
    const result = await campaignAPI.save(a)
    app.showSuccess('活动已保存')
    await sync(result.id, { tab: 0, refreshDraft: true })
  })
const decide = (approve: boolean) =>
  run(async () => {
    if (!review.value || (approve && !checked.value)) return
    await campaignAPI.review(review.value.id, {
      approve,
      qq: approve ? qq.value : '',
      pin: approve ? pin.value : '',
      reason: approve ? '' : reason.value,
    })
    app.showSuccess(approve ? '核验通过，已更新邀请进度' : '已退回')
    await sync(id.value, { page: data.value.members.length === 1 ? Math.max(1, page.value - 1) : page.value })
  })
const grant = () =>
  run(async () => {
    if (!uid.value || !selected.value) return
    if (!receiver.value) {
      const u = await getById(uid.value)
      if (u.status !== 'active') throw new Error('该用户不可收卡')
      key = Array.from(crypto.getRandomValues(new Uint8Array(16)), (v) =>
        v.toString(16).padStart(2, '0'),
      ).join('')
      receiver.value = u.email || u.username || String(u.id)
      return
    }
    await campaignAPI.grant(
      id.value,
      { user_id: uid.value, count: qty.value, note: note.value, version: selected.value.version },
      key,
    )
    receiver.value = ''
    uid.value = undefined
    note.value = ''
    qty.value = 1
    app.showSuccess('卡券已发送')
    await sync(id.value, { page: 1 })
  })
onMounted(() => load(0))
</script>
<style scoped>
td,
th {
  padding: 10px 14px 10px 0;
}
</style>
