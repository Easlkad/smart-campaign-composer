<script setup lang="ts">
import AppLink from '../components/AppLink.vue'
</script>

<template>
  <main>
    <h1>Sayfa bulunamadı</h1>
    <p><AppLink :to="{ screen: 'campaigns' }">Kampanyalara dönün</AppLink></p>
  </main>
</template>
