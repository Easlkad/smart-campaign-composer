<script setup lang="ts">
import { errorMessage } from '../api/errorMessage.ts'
import { ApiError } from '../api/http.ts'
import EntryPage from '../components/EntryPage.vue'

defineEmits<{ retry: [] }>()

const explanation = errorMessage(new ApiError('unreachable'))
</script>

<template>
  <EntryPage title="Bağlantı kurulamadı">
    <p role="alert">{{ explanation }}</p>
    <div><button type="button" @click="$emit('retry')">Yeniden dene</button></div>
  </EntryPage>
</template>
