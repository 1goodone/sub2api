<template>
  <article class="model-ticket">
    <div class="flex items-center justify-between gap-2 text-xs font-medium">
      <span class="tracking-widest">SUB2 / 模型特权卡</span><slot />
    </div>
    <div class="mt-4 flex flex-wrap items-baseline gap-2">
      <strong class="text-5xl font-semibold text-teal-200">{{ spec.pay_percent / 10 }}</strong> 折
      <span class="ml-2">{{
        spec.activated_at && spec.ends_at
          ? durationLabel(Math.round((Date.parse(spec.ends_at) - Date.parse(spec.activated_at)) / 1000))
          : spec.hours + ' 小时'
      }}</span>
    </div>
    <div class="mt-2 break-all font-mono text-base">{{ spec.model || '请选择计费模型' }}</div>
    <div
      class="ticket-end mt-4 flex flex-wrap justify-between gap-1 border-t border-dashed border-blue-100/40 pt-3 text-xs"
    >
      <span>{{ spec.cap ? '最高减 ' + usd(spec.cap) : '不限额' }}</span
      ><span>{{ validity }}</span>
    </div>
  </article>
</template>
<script setup lang="ts">
import { usd, durationLabel, type CardSpec } from '@/api/campaigns'
defineProps<{
  spec: CardSpec & { activated_at?: string | null; ends_at?: string | null }
  validity: string
}>()
</script>
<style scoped>
.model-ticket {
  position: relative;
  isolation: isolate;
  overflow: hidden;
  padding: 20px;
  color: #f0f9ff;
  border-radius: 15px;
  background:
    radial-gradient(ellipse at 105% 0%, #1986ad, transparent 52%), linear-gradient(110deg, #0b2348, #163b71);
  box-shadow: 0 5px 14px #193f6914;
}
.model-ticket::before {
  content: '';
  position: absolute;
  top: -63px;
  right: -55px;
  transform: rotate(32deg);
  z-index: -1;
  width: 185px;
  height: 247px;
  background: repeating-radial-gradient(ellipse, #b8ffe95c 0 1px, transparent 1.5px 5px);
  mask-image: radial-gradient(ellipse, transparent 18%, #000 45%, transparent 73%);
}
.ticket-end {
  position: relative;
}
.ticket-end::before,
.ticket-end::after {
  content: '';
  position: absolute;
  top: -8px;
  width: 15px;
  height: 15px;
  border-radius: 50%;
  background: white;
}
.ticket-end::before {
  left: -27px;
}
.ticket-end::after {
  right: -27px;
}
:global(.dark) .ticket-end::before,
:global(.dark) .ticket-end::after {
  background: #182331;
}
</style>
