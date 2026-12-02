<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import * as echarts from 'echarts';
import type { RunEntry } from '../types/gc';

const props = defineProps<{
  primary: RunEntry | null;
  secondary: RunEntry | null;
  livePreviewActive?: boolean;
}>();

const chartEl = ref<HTMLDivElement | null>(null);
let chart: echarts.ECharts | null = null;
let resizeObserver: ResizeObserver | null = null;

function readCssToken(name: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}

function signalColor(detectorType: string): string {
  return detectorType === 'FID' ? readCssToken('--gc-signal-fid') : readCssToken('--gc-signal-tcd');
}

function renderChart() {
  if (!chart) return;

  const bgSurface = readCssToken('--gc-bg-surface');
  const textPrimary = readCssToken('--gc-text-primary');
  const axisColor = readCssToken('--gc-chart-axis');
  const gridColor = readCssToken('--gc-chart-grid');
  const series: echarts.SeriesOption[] = [];
  let yUnit = 'signal';

  if (props.primary) {
    yUnit = props.primary.result.response_unit;
    const dataA = props.primary.result.time_s.map((t, idx) => [t, props.primary!.result.response[idx]]);
    series.push({
      name: `${props.primary.label} (${props.primary.result.detector_type})`,
      type: 'line',
      showSymbol: false,
      sampling: 'lttb',
      lineStyle: { width: 2, color: signalColor(props.primary.result.detector_type) },
      data: dataA,
    });
  }

  if (props.secondary) {
    const dataB = props.secondary.result.time_s.map((t, idx) => [t, props.secondary!.result.response[idx]]);
    series.push({
      name: `${props.secondary.label} (${props.secondary.result.detector_type})`,
      type: 'line',
      showSymbol: false,
      sampling: 'lttb',
      lineStyle: { width: 2, type: 'dashed', color: signalColor(props.secondary.result.detector_type) },
      data: dataB,
    });
  }

  chart.setOption(
    {
      animation: false,
      backgroundColor: bgSurface,
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'cross' },
      },
      legend: {
        top: 8,
        right: 12,
        textStyle: { color: textPrimary, fontSize: 12 },
      },
      grid: {
        left: 72,
        right: 28,
        top: 44,
        bottom: 64,
      },
      xAxis: {
        type: 'value',
        name: 'Time (s)',
        nameLocation: 'middle',
        nameGap: 26,
        axisLine: { lineStyle: { color: axisColor } },
        splitLine: { lineStyle: { color: gridColor } },
      },
      yAxis: {
        type: 'value',
        name: `Response (${yUnit})`,
        axisLine: { lineStyle: { color: axisColor } },
        splitLine: { lineStyle: { color: gridColor } },
      },
      dataZoom: [
        { type: 'inside', xAxisIndex: 0 },
        { type: 'slider', xAxisIndex: 0, height: 20, bottom: 10 },
      ],
      series,
    },
    true,
  );
}

onMounted(() => {
  if (!chartEl.value) return;
  chart = echarts.init(chartEl.value);
  renderChart();
  resizeObserver = new ResizeObserver(() => {
    chart?.resize();
  });
  resizeObserver.observe(chartEl.value);
});

watch(() => [props.primary, props.secondary], renderChart);

onBeforeUnmount(() => {
  resizeObserver?.disconnect();
  chart?.dispose();
  chart = null;
});
</script>

<template>
  <div class="chart-wrapper">
    <div v-if="livePreviewActive" class="live-badge">实时预览计算中...</div>
    <div v-if="!primary && !secondary" class="chart-empty">
      尚未运行仿真。拖动左侧滑杆或点击“预览计算”即可生成色谱曲线（本地 ECharts 渲染，无外网依赖）。
    </div>
    <div ref="chartEl" class="chart-canvas" />
  </div>
</template>

<style scoped>
.chart-wrapper {
  position: relative;
  border: 1px solid var(--gc-border-default);
  border-radius: var(--gc-radius-lg);
  background: var(--gc-bg-surface);
  box-shadow: var(--gc-shadow-card);
  height: 360px;
}

.chart-canvas {
  width: 100%;
  height: 100%;
}

.live-badge {
  position: absolute;
  top: var(--gc-space-2);
  left: var(--gc-space-3);
  z-index: 2;
  background: var(--gc-color-primary-soft);
  color: var(--gc-color-primary);
  border: 1px solid var(--gc-color-primary-border);
  border-radius: var(--gc-radius-pill);
  padding: 2px var(--gc-space-2);
  font-size: var(--gc-text-xs);
  font-weight: 600;
}

.chart-empty {
  position: absolute;
  inset: var(--gc-space-4);
  display: flex;
  align-items: center;
  justify-content: center;
  border: 1px dashed var(--gc-border-strong);
  border-radius: var(--gc-radius-md);
  background: var(--gc-bg-subtle);
  color: var(--gc-text-secondary);
  font-size: var(--gc-text-sm);
  padding: var(--gc-space-4);
  text-align: center;
  pointer-events: none;
  z-index: 1;
}
</style>
