<template>
  <AppLayout>
    <main class="mx-auto max-w-6xl space-y-5 text-sm text-gray-900 dark:text-gray-100">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <h1 class="text-2xl font-semibold">活动管理</h1>
        <div v-if="tab !== 4" class="flex flex-wrap items-center gap-2">
          <button class="btn btn-secondary" :disabled="busy" @click="load(id)">刷新</button>
          <button class="btn btn-secondary" :disabled="busy || !selected" @click="create(true)">
            复制活动
          </button>
          <button class="btn btn-primary" :disabled="busy" @click="create(false)">新建活动</button>
        </div>
      </header>
      <select
        v-if="tab !== 2 && tab !== 4 && data.events.length"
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
          v-for="(label, i) in ['邀请配置', firstRecharge ? '邀请记录' : '入群核验', '直接发卡', '按码核算', '消费奖励']"
          :key="i"
          :disabled="busy || (!id && (i === 1 || i === 3))"
          :aria-pressed="tab === i"
          class="border-b-2 pb-3 font-medium disabled:opacity-50"
          :class="tab === i ? 'border-primary-500 text-primary-600' : 'border-transparent'"
          @click="switchTab(i)"
        >
          {{ label }} {{ i === 1 && !firstRecharge ? '(' + (id ? data.pending : 0) + ')' : '' }}
        </button>
      </nav>
      <p v-if="error" role="alert" class="text-red-500">{{ error }}</p>
      <div v-if="(tab === 1 || tab === 3) && id" class="flex flex-wrap items-center justify-between gap-3">
        <form class="flex min-w-0 gap-2" @submit.prevent="queryPage(1, search)">
          <input
            v-model.trim="search"
            maxlength="64"
            class="input min-w-0"
            :placeholder="tab === 3 && !details ? '搜索邀请人 UID 或活动码' : '搜索受邀人 UID 或活动码'"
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
      <SpendEditor v-if="tab === 4" />
      <CampaignEditor v-else-if="tab === 0" v-model="draft" :busy="busy" @save="save" />
      <div v-else-if="selected && tab === 1" class="grid items-start gap-5 md:grid-cols-5">
        <section class="card space-y-3 p-4 md:col-span-2">
          <h2 class="font-semibold">{{ keyword ? '搜索结果 · ' + total : selected.rules.first_recharge ? '受邀好友 · ' + total : '待核验 · ' + data.pending }}</h2>
          <button
            v-for="m in data.members"
            :disabled="busy"
            :key="m.id"
            class="block w-full rounded-lg border p-3 text-left dark:border-dark-600"
            :class="review?.id === m.id ? 'border-primary-500 bg-primary-50 dark:bg-dark-700' : ''"
            @click="focus = m.id"
          >
            <strong>#{{ m.user_id }}</strong> · {{ stage(m, selected.rules) }} {{ firstRecharge ? '' : m.qq_mask }}<br />
            {{ m.code }} · ¥{{ m.paid }}
          </button>
          <p v-if="!data.members.length" role="status">
            <template v-if="keyword">本期没有匹配的绑定记录，请核对受邀人 UID 或活动码。</template>
            <template v-else-if="selected.rules.first_recharge">暂无受邀好友。</template>
            <template v-else-if="!selected.rules.qq">本期无需入群核验。</template>
            <template v-else>暂无待核验申请。用户生成核验码后才会出现在这里，也可搜索 UID 查看进度。</template>
          </p>
        </section>
        <section v-if="review" class="card space-y-4 p-5 md:col-span-3">
          <h2 class="font-semibold">
            受邀用户 #{{ review.user_id }}<span v-if="!firstRecharge && review.qq_mask"> · QQ {{ review.qq_mask }}</span>
          </h2>
          <p>邀请人 #{{ review.owner_id }} · {{ review.code }} · {{ firstRecharge ? '首笔计入' : '已实付' }} ¥{{ review.paid }}</p>
          <div v-if="review.review !== 'pending'" class="space-y-2 rounded-lg bg-gray-50 p-3 dark:bg-dark-700">
            <p v-if="review.reason">退回原因：{{ review.reason }}</p>
            <p v-if="selected.rules.first_recharge">首笔实付满 ¥{{ selected.rules.payment }} 自动发卡 · {{ stage(review, selected.rules) }}</p>
            <p v-else-if="!selected.rules.qq">本期无需入群核验，实付达标后自动计入邀请。</p>
            <p v-else-if="review.review === 'approved'">入群核验已通过，{{ stage(review, selected.rules) }}。</p>
            <p v-else-if="!selected.enabled">活动已停用，暂时无法提交申请。</p>
            <p v-else-if="today(0) > selected.rules.end">活动已结束，无法再提交申请。</p>
            <p v-else-if="review.paid < selected.rules.payment">
              实付满 ¥{{ selected.rules.payment }} 后才能提交入群核验。
            </p>
            <p v-else>
              充值已达标。请受邀人在「活动中心 → 活动大厅」第 3 步填写入群 QQ，点击「生成核验码」后私信群管理员。收到后刷新本页。
            </p>
          </div>
          <p v-else-if="!selected.enabled" class="text-orange-600">活动已停用，重新启用后可继续核验。</p>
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
            v-if="review.review === 'pending'"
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
      <DirectGrant v-else-if="tab === 2" :data="data" :busy="busy" :page="page" @page="queryPage" @granted="queryPage(1)" />
      <section v-else-if="selected" class="card space-y-4 p-4">
        <button v-if="details" class="btn btn-secondary" :disabled="busy" @click="showCodes">
          ← 返回活动码列表
        </button>
        <button v-else class="btn btn-secondary" :disabled="busy" @click="showEntries('')">
          查看全部绑定明细
        </button>
        <template v-if="!details">
          <div class="overflow-x-auto">
            <table class="w-full whitespace-nowrap text-left">
              <thead>
                <tr>
                  <th>活动码</th>
                  <th>邀请人</th>
                  <th>绑定</th>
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
            达标实付只计当前达标的好友。独立发卡请到「直接发卡」查询。原活动手动发放
            {{ data.manual_total }} 张，已减 {{ usd(data.manual_saved) }}。
          </p>
          <p v-if="!data.codes.length">暂无匹配的活动码</p>
        </template>
        <template v-else>
          <h2 class="font-semibold">{{ filter || '全部活动码' }} · 绑定明细</h2>
          <div
            v-for="m in data.members"
            :key="m.id"
            class="flex flex-wrap justify-between gap-2 border-t pt-2 dark:border-dark-700"
          >
            <span>用户 #{{ m.user_id }} · {{ m.code }} · {{ dateTime(m.bound_at) }}</span
            ><span
              >¥{{ m.paid }} · {{ stage(m, selected.rules) }} {{ m.reviewed_by ? ' · 操作员 #' + m.reviewed_by : '' }}</span
            >
          </div>
          <p v-if="!data.members.length">暂无绑定记录</p>
        </template>
      </section>
    </main>
  </AppLayout>
</template>
<script setup lang="ts">
import SpendEditor from '@/components/campaigns/SpendEditor.vue'
import { computed, onMounted, ref, watch } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import CampaignEditor from '@/components/campaigns/CampaignEditor.vue'
import DirectGrant from '@/components/campaigns/DirectGrant.vue'
import { campaignAPI, usd, dateTime, stage, type Campaign, emptyCampaignAdmin } from '@/api/campaigns'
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
      payment: 5,
      first_recharge: true,
      qq: false,
      group: '',
      start: today(0),
      end: today(30),
      tiers: [],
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
const firstRecharge = computed(() => (selected.value || draft.value).rules.first_recharge)
const filter = ref(''),
  search = ref(''),
  focus = ref(0)
const keyword = ref('')
const page = ref(1)
const details = ref(false)
const total = computed(() => data.value.total)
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
  const showMembers = target === 1 && data.value.events.find((a) => a.id === cid)?.rules.first_recharge
  const view = code !== undefined || showMembers ? 'members' : views[target]
  const result = await campaignAPI.admin(cid, view, current, term, code ?? '')
  const changed =
    cid !== id.value || selected.value?.version !== result.events.find((a) => a.id === cid)?.version
  data.value = result
  tab.value = target
  page.value = current
  keyword.value = search.value = term
  details.value = code !== undefined
  filter.value = code ?? ''
  id.value = cid || (target === 2 || !options.refreshDraft ? 0 : result.events[0]?.id || 0)
  if (selected.value && (changed || options.refreshDraft)) draft.value = clone(selected.value)
}
const load = (cid: number) => run(() => sync(cid, { refreshDraft: true }))
function switchTab(target: number) {
  if (target === 4) {
    error.value = ''
    tab.value = target
    return
  }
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
    if (review.value?.review !== 'pending' || (approve && !checked.value)) return
    await campaignAPI.review(review.value.id, {
      approve,
      qq: approve ? qq.value : '',
      pin: approve ? pin.value : '',
      reason: approve ? '' : reason.value,
    })
    app.showSuccess(approve ? '核验通过，已更新邀请进度' : '已退回')
    await sync(id.value, { page: data.value.members.length === 1 ? Math.max(1, page.value - 1) : page.value })
  })
onMounted(() => load(0))
</script>
<style scoped>
td,
th {
  padding: 10px 14px 10px 0;
}
</style>
