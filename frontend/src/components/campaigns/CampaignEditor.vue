<template>
  <form class="grid items-start gap-5 lg:grid-cols-5" @submit.prevent="emit('save', draft)">
    <section class="card space-y-5 p-5 lg:col-span-3">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h2 class="text-lg font-semibold">{{ draft.id ? '编辑活动' : '新建活动' }}</h2>
        <label class="flex items-center gap-2"
          ><input v-model="draft.enabled" :disabled="busy" type="checkbox" />启用活动</label
        >
      </div>
      <p v-if="draft.locked" class="text-amber-600">已有参与记录，只可切换启用状态。修改规则请复制活动。</p>
      <fieldset :disabled="draft.locked || busy" class="min-w-0 space-y-4 disabled:opacity-75">
        <label class="block"
          >活动名称<input v-model.trim="r.name" class="input" required maxlength="60"
        /></label>
        <label class="block"
          >计费模型 ID<input
            v-model.trim="r.model"
            required
            class="input"
            list="cp-models"
            placeholder="填写完整模型 ID"
          />
          <datalist id="cp-models">
            <option
              v-for="model in ['gpt-6.3-astra', 'gpt-6-astra', 'gpt-6.1-terra', 'gpt-6.1-sol', 'gpt-6-luna']"
              :key="model"
              :value="model"
            />
          </datalist>
        </label>
        <div class="grid gap-3 sm:grid-cols-2">
          <label
            >使用折扣（折）<input
              v-model.number="discount"
              class="input"
              required
              type="number"
              min="0.1"
              max="9.9"
              step="0.1"
          /></label>
          <label
            >激活后可用（小时）<input
              v-model.number="r.hours"
              class="input"
              required
              type="number"
              min="1"
              max="8760"
          /></label>
        </div>
        <label class="block"
          >单卡最多减免（站内 USD，0 为不限额）<input
            v-model.number="r.cap"
            required
            type="number"
            min="0"
            max="100000"
            step="0.01"
            class="input"
        /></label>
        <label class="block"
          >可激活期限<select
            class="input"
            :value="r.days === 0 ? 'fixed' : 'relative'"
            @change="toggleValidity"
          >
            <option value="relative">领卡后 N 天内</option>
            <option value="fixed">指定日期内</option>
          </select></label
        >
        <div v-if="r.days === 0" class="grid gap-3 sm:grid-cols-2">
          <label>最早激活日<input v-model="r.valid_from" required type="date" class="input" /></label>
          <label
            >最晚激活日<input v-model="r.valid_to" :min="r.end" required type="date" class="input"
          /></label>
        </div>
        <label v-else class="block"
          >领取后天数<input v-model.number="r.days" class="input" required type="number" min="1" max="365"
        /></label>
        <h3 class="border-t pt-4 font-semibold dark:border-dark-700">参与条件 · 北京时间，含首尾两天</h3>
        <div class="grid gap-3 sm:grid-cols-2">
          <label>活动开始<input v-model="r.start" required type="date" class="input" /></label>
          <label>活动结束<input v-model="r.end" :min="r.start" required type="date" class="input" /></label>
        </div>
        <label class="block"
          >每位好友累计实付门槛（人民币）<input
            v-model.number="r.payment"
            class="input"
            required
            min="0.01"
            max="100000"
            step="0.01"
            type="number"
        /></label>
        <label class="flex items-center gap-2"
          ><input v-model="r.qq" type="checkbox" />需管理员核验 QQ 群成员身份</label
        >
        <label v-if="r.qq" class="block"
          >QQ 群号<input
            v-model.trim="r.group"
            class="input"
            required
            inputmode="numeric"
            pattern="[1-9][0-9]{4,11}"
            placeholder="用户可见的入群群号"
        /></label>
        <div class="flex items-center justify-between">
          <strong>阶梯奖励</strong>
          <button
            type="button"
            :disabled="r.tiers.length >= 8"
            class="btn btn-secondary"
            @click="r.tiers.push({ people: (r.tiers.at(-1)?.people || 0) + 1, cards: 1 })"
          >
            添加一档
          </button>
        </div>
        <div v-for="(t, i) in r.tiers" :key="i" class="flex items-end gap-2">
          <label class="min-w-0 flex-1"
            >达标人数<input
              v-model.number="t.people"
              required
              type="number"
              class="input"
              :min="i ? r.tiers[i - 1].people + 1 : 1"
              max="99999"
          /></label>
          <label class="min-w-0 flex-1"
            >新增张数<input v-model.number="t.cards" type="number" class="input" required min="1" max="100"
          /></label>
          <button
            :disabled="r.tiers.length === 1"
            class="btn btn-secondary"
            type="button"
            @click="r.tiers.splice(i, 1)"
          >
            移除
          </button>
        </div>
      </fieldset>
      <button class="btn btn-primary w-full" :disabled="busy">
        {{ draft.enabled ? '保存并启用' : draft.id ? '保存并停用' : '保存草稿' }}
      </button>
    </section>
    <aside class="card space-y-4 p-5 lg:sticky lg:top-20 lg:col-span-2">
      <h2 class="font-semibold">用户卡面 · 实时预览</h2>
      <ModelTicket
        :spec="r"
        :validity="r.days ? '领卡后 ' + r.days + ' 天内激活' : r.valid_from + ' 至 ' + r.valid_to + ' 激活'"
      />
      <p>按指定模型的余额计费 Token 费用打折。每张卡单独激活，激活后用满设定时长或减免额度。</p>
      <div v-for="(t, i) in r.tiers" :key="i" class="flex justify-between">
        <span>满 {{ t.people }} 人</span><strong>{{ i ? '再' : '' }}送 {{ t.cards }} 张</strong>
      </div>
      <div class="rounded-lg bg-gray-50 p-3 dark:bg-dark-700">
        每位邀请人最多 {{ count }} 张 · {{ count * r.hours }} 小时<br />合计减免{{
          r.cap ? '上限 ' + usd(count * r.cap) : '不限额'
        }}
      </div>
      <p class="text-xs text-gray-500">
        停用期间不计新充值，暂停参与和核验。已发卡和待审申请保留，手动发卡单独核算。
      </p>
    </aside>
  </form>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { usd, type Campaign } from '@/api/campaigns'
import ModelTicket from './ModelTicket.vue'
defineProps<{ busy: boolean }>()
const draft = defineModel<Campaign>({ required: true })
const emit = defineEmits<{ save: [Campaign] }>()
const r = computed(() => draft.value.rules)
const discount = computed({
  get: () => r.value.pay_percent / 10,
  set: (v: number) => {
    r.value.pay_percent = Math.round(v * 10)
  },
})
const count = computed(() => r.value.tiers.reduce((n, t) => n + Number(t.cards), 0))
function toggleValidity() {
  const m = r.value
  if (m.days === 0) {
    m.days = 30
    delete m.valid_from
    delete m.valid_to
  } else {
    m.days = 0
    m.valid_from = m.start
    m.valid_to = m.end
  }
}
</script>
