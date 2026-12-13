<template>
  <div class="space-y-4">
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
      >可激活期限<select class="input" :value="r.days === 0 ? 'fixed' : 'relative'" @change="toggleValidity">
        <option value="relative">领卡后 N 天内</option>
        <option value="fixed">指定日期内</option>
      </select></label
    >
    <div v-if="r.days === 0" class="grid gap-3 sm:grid-cols-2">
      <label>最早激活日<input v-model="r.valid_from" required type="date" class="input" /></label>
      <label
        >最晚激活日<input v-model="r.valid_to" :min="end || r.valid_from" required type="date" class="input"
      /></label>
    </div>
    <label v-else class="block"
      >领取后天数<input v-model.number="r.days" class="input" required type="number" min="1" max="365"
    /></label>
  </div>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import type { CardTerms } from '@/api/campaigns'
const props = defineProps<{ start?: string; end?: string }>()
const r = defineModel<CardTerms>({ required: true })
const discount = computed({
  get: () => r.value.pay_percent / 10,
  set: (v: number) => {
    r.value.pay_percent = Math.round(v * 10)
  },
})
function toggleValidity() {
  const m = r.value
  if (m.days === 0) {
    m.days = 30
    delete m.valid_from
    delete m.valid_to
  } else {
    m.days = 0
    m.valid_from = props.start || new Date(Date.now() + 8 * 3600000).toISOString().slice(0, 10)
    m.valid_to = props.end || m.valid_from
  }
}
</script>
