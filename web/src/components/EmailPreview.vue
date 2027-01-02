<script setup lang="ts">
import SenderAvatar from './SenderAvatar.vue'

/** The email as the customer sees it after opening it. */
defineProps<{ subject: string; body: string; recipient: string }>()
</script>

<template>
  <article class="email" aria-label="Email önizlemesi">
    <header>
      <h3 class="subject" :class="{ empty: !subject }">{{ subject || 'Email konusu boş.' }}</h3>
      <div class="from">
        <SenderAvatar />
        <div>
          <p class="sender">Gönderen adınız</p>
          <p class="recipient">Alıcı: {{ recipient }}</p>
        </div>
      </div>
    </header>
    <p class="body" :class="{ empty: !body }">{{ body || 'Email metni boş.' }}</p>
  </article>
</template>

<style scoped src="./EmailPreview.css"></style>
