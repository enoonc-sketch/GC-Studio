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

function renderChart() {
  if (!chart) return;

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
      lineStyle: { width: 2, color: '#1d4ed8' },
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
      lineStyle: { width: 2, type: 'dashed', color: '#dc2626' },
      data: dataB,
    });
  }

  chart.setOption(
    {
      animation: false,
      backgroundColor: '#ffffff',
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'cross' },
      },
      legend: {
        top: 8,
        left: 12,
        textStyle: { color: '#111827', fontSize: 12 },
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
        axisLine: { lineStyle: { color: '#374151' } },
        splitLine: { lineStyle: { color: '#e5e7eb' } },
      },
      yAxis: {
        type: 'value',
        name: `Response (${yUnit})`,
        axisLine: { lineStyle: { color: '#374151' } },
        splitLine: { lineStyle: { color: '#e5e7eb' } },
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
  border: 1px solid #d1d5db;
  border-radius: 6px;
  background: #ffffff;
  height: 360px;
}

.chart-canvas {
  width: 100%;
  height: 100%;
}

.live-badge {
  position: absolute;
  top: 10px;
  right: 12px;
  z-index: 2;
  background: #eff6ff;
  color: #1d4ed8;
  border: 1px solid #93c5fd;
  border-radius: 4px;
  padding: 2px 8px;
  font-size: 11px;
  font-weight: 600;
}

.chart-empty {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #6b7280;
  font-size: 13px;
  padding: 16px;
  text-align: center;
  pointer-events: none;
  z-index: 1;
}
</style>
