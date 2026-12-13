<template>
  <section
    class="card min-w-0 bg-gradient-to-br from-primary-50 to-white p-5 dark:from-dark-800 dark:to-dark-900"
  >
    <header class="flex items-center justify-between gap-3">
      <h2 class="break-all text-base font-semibold">{{ offer.name }}</h2>
      <button
        class="min-h-10 shrink-0 text-primary-600 dark:text-primary-400"
        :aria-expanded="expanded"
        @click="expanded = !expanded"
      >
        {{ expanded ? '收起规则' : '活动规则' }}
      </button>
    </header>
    <div class="my-3 flex flex-wrap items-center gap-4">
      <span v-if="best" class="text-xl font-semibold text-primary-600 dark:text-primary-400">
        <strong class="text-5xl">{{ best.pay_percent / 10 }}</strong> 折
      </span>
      <div class="min-w-0">
        <b class="break-all text-base">{{ offer.model }}</b>
        <p class="text-emerald-700 dark:text-emerald-400">{{ best ? '已自动生效' : '消费达标自动享折扣' }}</p>
      </div>
    </div>
    <p v-if="best?.ends_at" class="text-gray-600 dark:text-gray-300">
      {{ dateTime(best.ends_at) }} 到期
      <span v-if="best.cap"> · 还可省 {{ usd(best.cap - best.used) }}</span>
    </p>
    <div class="mt-5 flex flex-wrap items-center justify-between gap-1">
      <span v-if="next">
        再消费 <b class="text-primary-600 dark:text-primary-400">{{ usd(next.amount - offer.spent) }}</b
        >， 可得 <b class="text-primary-600 dark:text-primary-400">{{ next.pay_percent / 10 }} 折卡</b>
      </span>
      <b v-else>本期奖励已全部获得</b>
      <span class="text-gray-600 dark:text-gray-300"
        >{{ offer.period_days === 1 ? '今日' : '本期' }}已消费 {{ usd(offer.spent) }}</span
      >
    </div>
    <div
      class="mt-2 h-2 overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700"
      role="progressbar"
      aria-label="下一档进度"
      :aria-valuenow="percent"
    >
      <div class="h-full rounded-full bg-primary-600" :style="{ width: percent + '%' }"></div>
    </div>
    <div v-if="expanded" class="mt-4 space-y-3 text-[13px]">
      <table class="w-full text-left">
        <thead>
          <tr>
            <th>全站实扣</th>
            <th>折扣</th>
            <th>时长</th>
            <th class="text-right">最多省</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="t in offer.tiers" :key="t.amount" class="border-b dark:border-dark-700">
            <td class="py-2">满 {{ usd(t.amount) }}</td>
            <td>{{ t.pay_percent / 10 }} 折</td>
            <td>{{ t.seconds % 3600 ? durationLabel(t.seconds) : t.seconds / 3600 + ' 小时' }}</td>
            <td class="text-right">{{ usd(t.cap) }}</td>
          </tr>
        </tbody>
      </table>
      <p>
        全站余额实扣累计，每 {{ offer.period_days }} 天重置，每档限一次。北京时间
        {{ dateTime(offer.resets_at) }} 本期结束。
      </p>
      <p>到账即计时，从下一笔起输入、输出和缓存自动打折。多卡按实际减免择优，不叠加，未选中的卡继续计时。</p>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { dateTime, durationLabel, usd, type ModelCard, type SpendProgress } from '@/api/campaigns'

const props = defineProps<{ offer: SpendProgress; cards: ModelCard[]; now: number }>()
const expanded = ref(false)
const next = computed(() => props.offer.tiers.find((t) => t.amount > props.offer.spent))
const percent = computed(() => (next.value ? Math.floor((props.offer.spent * 100) / next.value.amount) : 100))
// Show the best available rate. Actual savings also depend on the next charge and remaining caps.
const best = computed(
  () =>
    props.cards
      .filter(
        (c) =>
          c.model === props.offer.model &&
          !c.revoked &&
          c.activated_at &&
          Date.parse(c.activated_at) <= props.now &&
          c.ends_at &&
          Date.parse(c.ends_at) > props.now &&
          (!c.cap || c.used < c.cap),
      )
      .sort(
        (a, b) =>
          a.pay_percent - b.pay_percent || Date.parse(a.ends_at!) - Date.parse(b.ends_at!) || a.id - b.id,
      )[0],
)
</script>
