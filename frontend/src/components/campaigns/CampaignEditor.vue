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
        <CardFields v-model="draft.rules" :start="r.start" :end="r.end" />
        <h3 class="border-t pt-4 font-semibold dark:border-dark-700">参与条件 · 北京时间，含首尾两天</h3>
        <div class="grid gap-3 sm:grid-cols-2">
          <label>活动开始<input v-model="r.start" required type="date" class="input" /></label>
          <label>活动结束<input v-model="r.end" :min="r.start" required type="date" class="input" /></label>
        </div>
        <label class="block"
          >每位好友{{ r.first_recharge ? '首笔' : '累计' }}实付门槛（人民币）<input
            v-model.number="r.payment"
            class="input"
            required
            min="0.01"
            max="100000"
            step="0.01"
            type="number"
        /></label>
        <label v-if="!r.first_recharge" class="flex items-center gap-2"
          ><input v-model="r.qq" type="checkbox" />需管理员核验 QQ 群成员身份</label
        >
        <label v-if="r.qq || r.first_recharge" class="block"
          >QQ 群号{{ r.first_recharge ? '（选填，自愿加入）' : '' }}<input
            v-model.trim="r.group"
            class="input"
            :required="r.qq"
            inputmode="numeric"
            pattern="[1-9][0-9]{4,11}"
            placeholder="用户可见的入群群号"
        /></label>
        <div v-if="!r.first_recharge" class="flex items-center justify-between">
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
      <p v-if="r.first_recharge" class="rounded-lg bg-gray-50 p-3 dark:bg-dark-700">
        好友通过链接注册，首笔实付满 ¥{{ r.payment }}，邀请人自动得 1 张卡。每位好友限一次，邀请人数不限。
      </p>
      <div v-else class="rounded-lg bg-gray-50 p-3 dark:bg-dark-700">
        每位邀请人最多 {{ count }} 张 · {{ count * r.hours }} 小时<br />合计减免{{
          r.cap ? '上限 ' + usd(count * r.cap) : '不限额'
        }}
      </div>
      <p v-if="r.first_recharge" class="text-xs text-gray-500">
        首笔不足或停用期间到账，后续充值不补算。退款后不足门槛，对应卡券暂停。
      </p>
      <p v-else class="text-xs text-gray-500">
        停用期间不计新充值，暂停参与和核验。已发卡和待审申请保留，手动发卡单独核算。
      </p>
    </aside>
  </form>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { usd, type Campaign } from '@/api/campaigns'
import CardFields from './CardFields.vue'
import ModelTicket from './ModelTicket.vue'
defineProps<{ busy: boolean }>()
const draft = defineModel<Campaign>({ required: true })
const emit = defineEmits<{ save: [Campaign] }>()
const r = computed(() => draft.value.rules)
const count = computed(() => r.value.tiers.reduce((n, t) => n + Number(t.cards), 0))
</script>
