<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import * as echarts from 'echarts';
import type { ColumnComparisonItem } from '../types/gc';

const props = defineProps<{
  items: ColumnComparisonItem[];
}>();

const overlayEl = ref<HTMLDivElement | null>(null);
const rsBarEl = ref<HTMLDivElement | null>(null);

let overlayChart: echarts.ECharts | null = null;
let rsBarChart: echarts.ECharts | null = null;
let resizeObserver: ResizeObserver | null = null;

const ineligibleItems = computed(() =>
  props.items.filter((it) => it.applicability === 'not_applicable'),
);

function readCssToken(name: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}

function renderOverlayChart() {
  if (!overlayChart) return;

  const bgSurface = readCssToken('--gc-bg-surface');
  const textPrimary = readCssToken('--gc-text-primary');

  const series: echarts.SeriesOption[] = [];
  let yUnit = 'signal';

  props.items.forEach((item, idx) => {
    yUnit = item.response_unit || yUnit;
    const isBlocked = item.applicability === 'not_applicable';
    const complianceTag = isBlocked ? '不合规' : '合规';

    if (item.time_s && item.response && item.time_s.length > 0) {
      const pts = item.time_s.map((t, i) => [t, item.response![i]]);
      series.push({
        name: `${item.model_name} [实测仿真·${complianceTag}] #${idx + 1}`,
        type: 'line',
        showSymbol: false,
        sampling: 'lttb',
        lineStyle: {
          width: 2,
          type: isBlocked ? 'dashed' : 'solid',
        },
        data: pts,
      });
    } else {
      // Explicit fallback only when backend omits time_s/response; clearly labeled as un-sampled fallback.
      const pts: Array<[number, number]> = [];
      const maxT = Math.max(item.total_analysis_time_s || 100, 10);
      const steps = 200;
      const dt = maxT / steps;
      for (let s = 0; s <= steps; s++) {
        const t = s * dt;
        let y = 0;
        for (const c of item.components) {
          const z = (t - c.corrected_retention_time_s) / Math.max(c.sigma_s, 1e-6);
          const peakH = c.integrated_area / Math.max(c.sigma_s * Math.sqrt(2 * Math.PI), 1e-12);
          y += peakH * Math.exp(-0.5 * z * z);
        }
        pts.push([t, y]);
      }
      series.push({
        name: `${item.model_name} [无序列回退包络·${complianceTag}] #${idx + 1}`,
        type: 'line',
        showSymbol: false,
        lineStyle: {
          width: 2,
          type: 'dotted',
        },
        data: pts,
      });
    }
  });

  overlayChart.setOption(
    {
      animation: false,
      backgroundColor: bgSurface,
      title: {
        text: '多候选柱实测仿真曲线叠加（虚线为不合规柱）',
        left: 12,
        top: 6,
        textStyle: { fontSize: 13, color: textPrimary },
      },
      tooltip: { trigger: 'axis' },
      legend: { top: 28, left: 12, textStyle: { fontSize: 11, color: textPrimary } },
      grid: { left: 68, right: 24, top: 68, bottom: 42 },
      xAxis: { type: 'value', name: 'Time (s)', nameLocation: 'middle', nameGap: 24 },
      yAxis: { type: 'value', name: `Response (${yUnit})` },
      series,
    },
    true,
  );
}

function renderRsBarChart() {
  if (!rsBarChart) return;

  const bgSurface = readCssToken('--gc-bg-surface');
  const textPrimary = readCssToken('--gc-text-primary');
  const primaryColor = readCssToken('--gc-color-primary');
  const mutedColor = readCssToken('--gc-text-muted');
  const categories = props.items.map((item, idx) =>
    `${item.model_name} (${item.applicability === 'not_applicable' ? '不合规' : '合规'}) #${idx + 1}`,
  );
  const values = props.items.map((item) => {
    const val = item.min_resolution ?? 0;
    const isBlocked = item.applicability === 'not_applicable';
    return {
      value: val,
      itemStyle: {
        color: isBlocked ? mutedColor : primaryColor,
      },
    };
  });

  rsBarChart.setOption(
    {
      animation: false,
      backgroundColor: bgSurface,
      title: {
        text: '相邻峰最小分离度 Rs 对比（灰色为不合规柱，原输入顺序）',
        left: 12,
        top: 6,
        textStyle: { fontSize: 13, color: textPrimary },
      },
      tooltip: { trigger: 'axis' },
      grid: { left: 56, right: 24, top: 48, bottom: 56 },
      xAxis: {
        type: 'category',
        data: categories,
        axisLabel: { fontSize: 11, interval: 0 },
      },
      yAxis: {
        type: 'value',
        name: 'Min Rs',
      },
      series: [
        {
          name: 'Min Rs',
          type: 'bar',
          barMaxWidth: 42,
          data: values,
        },
      ],
    },
    true,
  );
}

function redrawAll() {
  renderOverlayChart();
  renderRsBarChart();
}

onMounted(() => {
  if (overlayEl.value) {
    overlayChart = echarts.init(overlayEl.value);
  }
  if (rsBarEl.value) {
    rsBarChart = echarts.init(rsBarEl.value);
  }
  redrawAll();
  resizeObserver = new ResizeObserver(() => {
    overlayChart?.resize();
    rsBarChart?.resize();
  });
  if (overlayEl.value) resizeObserver.observe(overlayEl.value);
  if (rsBarEl.value) resizeObserver.observe(rsBarEl.value);
});

watch(() => props.items, redrawAll, { deep: true });

onBeforeUnmount(() => {
  resizeObserver?.disconnect();
  overlayChart?.dispose();
  rsBarChart?.dispose();
  overlayChart = null;
  rsBarChart = null;
});
</script>

<template>
  <section class="compare-visual-card">
    <h3>候选柱仿真比较可视化（实测仿真序列 · 按输入顺序展示 · 不打分/不排序）</h3>

    <div v-if="ineligibleItems.length > 0" class="blocked-alert">
      <strong>不合规候选柱提示（已保留在图表与表格中，不静默丢弃）：</strong>
      <ul>
        <li v-for="b in ineligibleItems" :key="b.column_id">
          <strong>{{ b.model_name }} ({{ b.column_id }})</strong>：
          {{ b.applicability_reasons.map((r) => r.message).join('；') }}
        </li>
      </ul>
    </div>

    <div class="charts-row">
      <div ref="overlayEl" class="chart-box" />
      <div ref="rsBarEl" class="chart-box" />
    </div>

    <table class="cmp-table">
      <thead>
        <tr>
          <th>顺序</th>
          <th>候选柱</th>
          <th>适用性</th>
          <th>压降 Δp (Pa)</th>
          <th>死时间 tM (s)</th>
          <th>组分修正 tR (s)</th>
          <th>最小 Rs</th>
          <th>总分析时间 (s)</th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="(item, idx) in items"
          :key="item.column_id + idx"
          :class="{ 'row-blocked': item.applicability === 'not_applicable' }"
        >
          <td>#{{ idx + 1 }}</td>
          <td>
            <strong>{{ item.model_name }}</strong><br />
            <span class="muted">{{ item.column_length_m }} m × {{ (item.inner_diameter_m * 1000).toFixed(2) }} mm</span>
          </td>
          <td>
            <span class="tag" :class="item.applicability === 'applicable' ? 'tag-ok' : 'tag-no'">
              {{ item.applicability === 'applicable' ? '适用' : '不适用' }}
            </span>
            <div v-if="item.applicability_reasons.length > 0" class="reason-inline">
              {{ item.applicability_reasons.map((r) => r.message).join('；') }}
            </div>
          </td>
          <td>{{ item.pressure_drop_pa.toFixed(1) }}</td>
          <td>{{ item.dead_time_s.toFixed(3) }}</td>
          <td>
            <div v-for="c in item.components" :key="c.name">
              {{ c.name }}: {{ c.corrected_retention_time_s.toFixed(2) }} s
            </div>
          </td>
          <td>{{ item.min_resolution != null ? item.min_resolution.toFixed(3) : '—' }}</td>
          <td>{{ item.total_analysis_time_s.toFixed(2) }}</td>
        </tr>
      </tbody>
    </table>
  </section>
</template>

<style scoped>
.compare-visual-card {
  background: var(--gc-bg-surface);
  border: 1px solid var(--gc-border-default);
  border-radius: var(--gc-radius-lg);
  box-shadow: var(--gc-shadow-card);
  padding: var(--gc-space-4);
  display: flex;
  flex-direction: column;
  gap: var(--gc-space-3);
}

.compare-visual-card h3 {
  margin: 0;
  font-size: var(--gc-text-lg);
  color: var(--gc-text-primary);
}

.blocked-alert {
  background: var(--gc-severity-fault-bg);
  border: 1px solid var(--gc-severity-fault-border);
  color: var(--gc-severity-fault);
  border-radius: var(--gc-radius-md);
  padding: var(--gc-space-2) var(--gc-space-3);
  font-size: var(--gc-text-xs);
}

.blocked-alert ul {
  margin: var(--gc-space-1) 0 0;
  padding-left: 18px;
}

.charts-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--gc-space-3);
}

.chart-box {
  height: 300px;
  border: 1px solid var(--gc-border-subtle);
  border-radius: var(--gc-radius-md);
}

.cmp-table {
  width: 100%;
  border-collapse: collapse;
  font-size: var(--gc-text-xs);
}

.cmp-table th,
.cmp-table td {
  border: 1px solid var(--gc-border-subtle);
  padding: var(--gc-space-2);
  text-align: left;
  vertical-align: top;
}

.cmp-table td:nth-child(4),
.cmp-table td:nth-child(5),
.cmp-table td:nth-child(7),
.cmp-table td:nth-child(8) {
  font-family: var(--gc-font-mono);
  font-variant-numeric: tabular-nums;
  text-align: right;
  white-space: nowrap;
}

.cmp-table th {
  background: var(--gc-bg-subtle);
  color: var(--gc-text-primary);
  font-weight: 600;
}

.row-blocked {
  background: var(--gc-bg-subtle);
  color: var(--gc-text-secondary);
}

.tag {
  display: inline-block;
  padding: 2px var(--gc-space-2);
  border-radius: var(--gc-radius-pill);
  font-size: var(--gc-text-xs);
  font-weight: 600;
}

.tag-ok {
  background: var(--gc-status-ok-bg);
  color: var(--gc-status-ok);
  border: 1px solid var(--gc-status-ok-border);
}

.tag-no {
  background: var(--gc-severity-fault-bg);
  color: var(--gc-severity-fault);
  border: 1px solid var(--gc-severity-fault-border);
}

.reason-inline {
  margin-top: var(--gc-space-1);
  font-size: var(--gc-text-xs);
  color: var(--gc-severity-fault);
}

.muted {
  color: var(--gc-text-muted);
  font-size: var(--gc-text-xs);
}
</style>
