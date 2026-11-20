<script setup lang="ts">
import { useModel } from '@/stores/model'
import { tilde } from '@/composables/fmt'
const m = useModel()
</script>

<template>
  <div class="empty">
    <template v-if="m.selected && !m.owned(m.selected.sessionId)">
      <h2>{{ m.selected.name }}</h2>
      <div class="mono muted">{{ tilde(m.selected.cwd) }}</div>
      <div class="muted">{{ m.selected.isLive ? 'Running in another terminal' : 'Past session' }}</div>
      <button class="primary" @click="m.openSelected()">{{ m.selected.isLive ? 'Import into Burrow' : 'Resume' }} &#9166;</button>
    </template>
    <template v-else>
      <h2>Select a session, or press &#8984;N to start one</h2>
      <div class="muted">&#8984;N new &middot; &#8984;P find &middot; &#8984;D split right &middot; &#8679;&#8984;D split down &middot; &#8984;1-9 starred</div>
    </template>
  </div>
</template>
