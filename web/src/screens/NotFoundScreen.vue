<script setup lang="ts">
import AppLink from '../components/AppLink.vue'
import PageHeader from '../components/PageHeader.vue'

defineProps<{ title: string }>()
</script>

<template>
  <main>
    <PageHeader :title="title" />
    <p class="content">Bu adreste bir şey yok. <AppLink :to="{ screen: 'campaigns' }">Kampanyalara dönün</AppLink>.</p>
  </main>
</template>
