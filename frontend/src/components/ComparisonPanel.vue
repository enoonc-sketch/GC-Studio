<script setup lang="ts">
import { computed } from 'vue';
import type { RunEntry } from '../types/gc';

const props = defineProps<{
  primary: RunEntry | null;
  secondary: RunEntry | null;
}>();

const checksumMatch = computed(() => {
  if (!props.primary || !props.secondary) return null;
  return props.primary.result.result_checksum === props.secondary.result.result_checksum;
});

function fmt(val: number | undefined, digits = 6): string {
  if (val === undefined || !Number.isFinite(val)) return '—';
  if (Math.abs(val) > 0 && (Math.abs(val) < 1e-3 || Math.abs(val) >= 1e5)) {
    return val.toExponential(4);
  }
  return val.toFixed(digits);
}

function relDiffPct(a: number | undefined, b: number | undefined): string {
  if (a === undefined || b === undefined) return '—';
  const denom = Math.abs(a) > 0 ? Math.abs(a) : 1;
  const rel = (Math.abs(b - a) / denom) * 100;
  return `${rel.toExponential(2)}%`;
}
</script>

<template>
  <section class="compare-card">
    <div class="compare-header">
      <h3>结果指标与双次运行对照</h3>
      <span v-if="checksumMatch === true" class="badge badge-ok">
        [一致] SHA-256 校验和完全一致（满足 1e-9 复现要求）
      </span>
      <span v-else-if="checksumMatch === false" class="badge badge-diff">
        [差异] 两次运行参数或种子不同，结果已叠加对比
      </span>
    </div>

    <div v-if="!primary" class="empty-note">暂无运行结果。</div>

    <template v-else>
      <div class="summary-grid">
        <div>
          <strong>主曲线 (Run A)：</strong>{{ primary.label }}
          | 检测器：{{ primary.result.detector_type }} ({{ primary.result.response_unit }})
          | 总面积：{{ fmt(primary.result.total_area) }}
          | 饱和：{{ primary.result.saturated ? `是 (${primary.result.saturated_count} 点)` : '否' }}
        </div>
        <div v-if="secondary">
          <strong>对比曲线 (Run B)：</strong>{{ secondary.label }}
          | 检测器：{{ secondary.result.detector_type }} ({{ secondary.result.response_unit }})
          | 总面积：{{ fmt(secondary.result.total_area) }}
          | 饱和：{{ secondary.result.saturated ? `是 (${secondary.result.saturated_count} 点)` : '否' }}
        </div>
      </div>

      <table class="metrics-table">
        <thead>
          <tr>
            <th>组分</th>
            <th>tR (s) [A / B]</th>
            <th>峰高 (signal) [A / B]</th>
            <th>积分峰面积 [A / B]</th>
            <th>面积相对差</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(compA, idx) in primary.result.components" :key="compA.name + idx">
            <td>{{ compA.name }}</td>
            <td>
              {{ fmt(compA.m0.retention_time_s, 3) }}
              <template v-if="secondary?.result.components[idx]">
                / {{ fmt(secondary.result.components[idx].m0.retention_time_s, 3) }}
              </template>
            </td>
            <td>
              {{ fmt(compA.m1.peak_height_signal, 5) }}
              <template v-if="secondary?.result.components[idx]">
                / {{ fmt(secondary.result.components[idx].m1.peak_height_signal, 5) }}
              </template>
            </td>
            <td>
              {{ fmt(compA.integrated_area) }}
              <template v-if="secondary?.result.components[idx]">
                / {{ fmt(secondary.result.components[idx].integrated_area) }}
              </template>
            </td>
            <td>
              {{ relDiffPct(compA.integrated_area, secondary?.result.components[idx]?.integrated_area) }}
            </td>
          </tr>
        </tbody>
      </table>

      <div v-if="primary.result.resolutions.length > 0" class="rs-block">
        <h4>相邻峰分离度 Rs</h4>
        <table class="metrics-table">
          <thead>
            <tr>
              <th>峰对</th>
              <th>Rs (Run A)</th>
              <th v-if="secondary">Rs (Run B)</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(pair, idx) in primary.result.resolutions" :key="idx">
              <td>{{ pair.component_1 }} / {{ pair.component_2 }}</td>
              <td>{{ fmt(pair.resolution, 4) }}</td>
              <td v-if="secondary">{{ fmt(secondary.result.resolutions[idx]?.resolution, 4) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </section>
</template>

<style scoped>
.compare-card {
  border: 1px solid var(--gc-border-default);
  border-radius: var(--gc-radius-lg);
  background: var(--gc-bg-surface);
  box-shadow: var(--gc-shadow-card);
  padding: var(--gc-space-4);
}

.compare-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--gc-space-3);
  margin-bottom: var(--gc-space-3);
}

.compare-header h3 {
  margin: 0;
  font-size: var(--gc-text-lg);
  color: var(--gc-text-primary);
}

.badge {
  font-size: var(--gc-text-xs);
  padding: 2px var(--gc-space-2);
  border-radius: var(--gc-radius-pill);
  font-weight: 600;
}

.badge-ok {
  background: var(--gc-status-ok-bg);
  color: var(--gc-status-ok);
  border: 1px solid var(--gc-status-ok-border);
}

.badge-diff {
  background: var(--gc-severity-info-bg);
  color: var(--gc-severity-info);
  border: 1px solid var(--gc-severity-info-border);
}

.summary-grid {
  display: flex;
  flex-direction: column;
  gap: var(--gc-space-1);
  font-size: var(--gc-text-xs);
  font-variant-numeric: tabular-nums;
  color: var(--gc-text-secondary);
  margin-bottom: var(--gc-space-3);
}

.metrics-table {
  width: 100%;
  border-collapse: collapse;
  font-size: var(--gc-text-xs);
}

.metrics-table th,
.metrics-table td {
  border: 1px solid var(--gc-border-subtle);
  padding: var(--gc-space-2);
  text-align: left;
}

.metrics-table td:not(:first-child) {
  font-family: var(--gc-font-mono);
  font-variant-numeric: tabular-nums;
  text-align: right;
  white-space: nowrap;
}

.metrics-table th {
  background: var(--gc-bg-subtle);
  color: var(--gc-text-primary);
  font-weight: 600;
}

.rs-block {
  margin-top: var(--gc-space-3);
}

.rs-block h4 {
  margin: 0 0 var(--gc-space-2);
  font-size: var(--gc-text-sm);
  color: var(--gc-text-primary);
}

.empty-note {
  color: var(--gc-text-secondary);
  font-size: var(--gc-text-sm);
  padding: var(--gc-space-4);
  background: var(--gc-bg-subtle);
  border: 1px dashed var(--gc-border-strong);
  border-radius: var(--gc-radius-md);
  text-align: center;
}
</style>
