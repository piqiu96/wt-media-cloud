<script setup>
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import ResourceNameLink from '../../../shared/ui/resource/ResourceNameLink.vue';
import { replicationPublicationLocation } from '../replication.js';

const props = defineProps({ to: { type: Object, required: true }, variant: String, size: String });
const route = useRoute(), router = useRouter();
const location = computed(() => replicationPublicationLocation(props.to, route.query));

function open(event) {
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.altKey || event.ctrlKey || event.shiftKey) return;
  event.preventDefault();
  const host = event.currentTarget.closest('.content-area') || document.scrollingElement;
  const state = window.history.state;
  const scroll = host?.scrollTop || 0;
  window.history.replaceState({ ...state, replicationScroll: scroll }, '');
  router.push(replicationPublicationLocation(props.to, route.query, scroll, state?.replicationListScroll ?? 0));
}
</script>

<template>
  <router-link :to="location" custom v-slot="{ href }">
    <t-button v-if="variant" tag="a" theme="default" :variant="variant" :size="size" :href="href" @click="open"><slot /></t-button>
    <ResourceNameLink v-else :href="href" @click="open"><slot /></ResourceNameLink>
  </router-link>
</template>
