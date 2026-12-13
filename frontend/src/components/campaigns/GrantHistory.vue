<template>
  <header class="flex flex-wrap items-baseline justify-between gap-2 px-5 py-4">
    <h2 class="font-semibold">手动发卡记录 <span class="ml-1 text-gray-500">{{ data.manual_total }} 张</span></h2>
    <p class="text-xs text-gray-500 dark:text-gray-400">
      含历史活动手动发卡，累计减免
      <strong class="tabular-nums text-emerald-700 dark:text-emerald-400">{{ usd(data.manual_saved) }}</strong>
    </p>
  </header>
  <p v-if="!rows.length" class="px-5 pb-6 text-gray-500">暂无发卡记录</p>
  <table v-else class="w-full text-left text-sm tabular-nums" aria-label="手动发卡记录">
    <thead class="hidden bg-gray-50 text-xs text-gray-500 dark:bg-dark-700 dark:text-gray-300 lg:table-header-group">
      <tr>
        <th scope="col">收卡用户</th>
        <th scope="col">模型与折扣</th>
        <th scope="col">状态</th>
        <th scope="col" class="text-right">已减免</th>
        <th scope="col">发放原因</th>
        <th scope="col">发卡时间 / 操作员</th>
        <th scope="col" class="text-right">操作</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="{ card, status } in rows" :key="card.id"
        class="grid grid-cols-2 items-center gap-2 border-t p-4 hover:bg-gray-50 dark:border-dark-700 dark:hover:bg-dark-700 lg:table-row">
        <td class="font-semibold"><span class="lg:hidden">收卡用户 </span>#{{ card.user_id }}</td>
        <td class="col-span-2 min-w-0 lg:max-w-48">
          <div class="break-all font-medium">{{ card.model }}</div>
          <span class="text-xs text-gray-500 dark:text-gray-400">{{ card.pay_percent / 10 }} 折 · {{ card.hours }} 小时</span>
        </td>
        <td class="col-start-2 row-start-1 whitespace-nowrap text-right lg:text-left">
          <span class="rounded px-2 py-1 text-xs font-medium" :class="status === '使用中'
            ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300'
            : 'bg-gray-100 text-gray-600 dark:bg-dark-600 dark:text-gray-200'">{{ status }}</span>
        </td>
        <td class="col-span-2 font-medium text-emerald-700 dark:text-emerald-400 lg:text-right">
          <span class="lg:hidden">已减免 </span>{{ usd(card.used) }}
        </td>
        <td class="col-span-2 break-all lg:max-w-48"><span class="lg:hidden">原因：</span>{{ card.note || '—' }}</td>
        <td class="text-xs text-gray-500 dark:text-gray-400">
          <time class="block" :datetime="card.issued_at">{{ dateTime(card.issued_at) }}</time>
          操作员 #{{ card.issuer_id }}
        </td>
        <td class="whitespace-nowrap text-right">
          <button v-if="card.manual_spec" type="button" class="py-1 font-medium text-primary-600 disabled:opacity-50 dark:text-primary-400"
            :disabled="busy" @click="emit('reuse', card.manual_spec)">复用卡片</button>
          <span v-else class="text-gray-400">—</span>
        </td>
      </tr>
    </tbody>
  </table>
  <Pagination v-if="data.manual_total > data.page_size" :total="data.manual_total" :page="page"
    :page-size="data.page_size" :show-page-size-selector="false" :inert="busy || undefined" @update:page="emit('page', $event)" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { cardStatus, dateTime, usd, type CampaignAdmin, type CardTerms } from '@/api/campaigns'
import Pagination from '@/components/common/Pagination.vue'

const props = defineProps<{ data: CampaignAdmin; page: number; busy: boolean }>()
const emit = defineEmits<{ reuse: [card: CardTerms]; page: [page: number] }>()
const rows = computed(() => {
  const now = Date.now()
  return props.data.manual.map(card => ({ card, status: cardStatus(card, now) }))
})
</script>

<style scoped>
@screen lg {
  th, td {
    padding: 12px 14px;
  }
}
</style>
