<script setup lang="ts">
import AppLink from '../components/AppLink.vue'
</script>

<template>
  <main>
    <h1>Sayfa bulunamadı</h1>
    <p><AppLink :to="{ screen: 'compose' }">Yeni kampanya oluşturun</AppLink></p>
  </main>
</template>
