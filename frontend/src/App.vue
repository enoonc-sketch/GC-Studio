<script setup lang="ts">
import { ref } from 'vue';
import ExperimentEditor from './pages/ExperimentEditor.vue';
import Teaching from './pages/Teaching.vue';

const activePage = ref<'editor' | 'teaching'>('editor');
</script>

<template>
  <nav class="app-nav">
    <span class="app-nav-brand">GC Studio</span>
    <div class="app-nav-tabs">
      <button
        type="button"
        class="app-nav-btn"
        :class="{ active: activePage === 'editor' }"
        @click="activePage = 'editor'"
      >
        实验编辑器
      </button>
      <button
        type="button"
        class="app-nav-btn"
        :class="{ active: activePage === 'teaching' }"
        @click="activePage = 'teaching'"
      >
        引导实验 (T1)
      </button>
    </div>
  </nav>
  <ExperimentEditor v-if="activePage === 'editor'" />
  <Teaching v-else />
</template>

<style>
*,
*::before,
*::after {
  box-sizing: border-box;
}

body {
  margin: 0;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
  background: #f3f4f6;
  color: #111827;
}

.app-nav {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 8px 20px;
  background: #ffffff;
  border-bottom: 1px solid #d1d5db;
}

.app-nav-brand {
  font-size: 14px;
  font-weight: 700;
  color: #111827;
}

.app-nav-tabs {
  display: flex;
  gap: 8px;
}

.app-nav-btn {
  padding: 5px 12px;
  border: 1px solid #d1d5db;
  border-radius: 6px;
  background: #ffffff;
  color: #374151;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
}

.app-nav-btn.active {
  background: #1d4ed8;
  border-color: #1d4ed8;
  color: #ffffff;
}
</style>
