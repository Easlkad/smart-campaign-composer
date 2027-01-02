<script setup lang="ts">
import SenderAvatar from './SenderAvatar.vue'

/** The SMS as the phone of a customer shows it. */
defineProps<{ text: string }>()
</script>

<template>
  <article class="phone" aria-label="SMS önizlemesi">
    <header>
      <SenderAvatar />
      <div>
        <p class="sender">Gönderen adınız</p>
        <p class="detail">SMS</p>
      </div>
    </header>
    <p v-if="text" class="bubble">{{ text }}</p>
    <p v-else class="detail empty">SMS metni boş.</p>
  </article>
</template>

<style scoped src="./SmsPreview.css"></style>
