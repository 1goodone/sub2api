<template>
  <button type="button" class="group relative text-left text-sm focus-visible:outline focus-visible:outline-primary-500"
    :aria-expanded="expanded">
    <slot />
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ isExpanded: () => boolean }>()
// Track the active row here instead of invalidating every slot of the data table.
const expanded = computed(() => props.isExpanded())
</script>
