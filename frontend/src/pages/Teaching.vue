<template>
  <div class="teaching-page">
    <header class="teaching-header">
      <h1>GC Studio 引导实验（T1）</h1>
      <p class="subtitle">先猜后算、滑杆调参实时联动。离线运行，学习进度保存在本地。</p>
    </header>

    <section v-if="errorMsg" class="error-banner">{{ errorMsg }}</section>

    <section class="lab-grid">
      <div
        v-for="lab in labs"
        :key="lab.id"
        class="lab-card"
        :class="{ active: selectedLab && selectedLab.id === lab.id }"
        @click="selectLab(lab)"
      >
        <div class="lab-card-top">
          <span class="lab-code">{{ lab.code }}</span>
          <span class="status-badge" :class="statusOf(lab.id)">
            {{ statusLabel(statusOf(lab.id)) }}
          </span>
        </div>
        <h3>{{ lab.title }}</h3>
        <p class="lab-goal">{{ lab.goal }}</p>
        <div class="lab-meta">
          <span>预计 {{ lab.estimated_steps }} 步</span>
          <span>{{ lab.engine_capability }}</span>
        </div>
      </div>
    </section>

    <section v-if="selectedLab" class="lab-workspace">
      <div class="workspace-header">
        <div>
          <h2>{{ selectedLab.code }}：{{ selectedLab.title }}</h2>
          <p>{{ selectedLab.goal }}</p>
        </div>
        <button
          class="btn-complete"
          :disabled="saving"
          @click="markCompleted(selectedLab.id)"
        >
          {{ statusOf(selectedLab.id) === 'completed' ? '已完成本实验' : '完成本实验' }}
        </button>
      </div>

      <div class="workspace-body">
        <div class="guide-panel">
          <h3>操作指引（先猜后算）</h3>
          <ol>
            <li v-for="(step, idx) in activeGuide.steps" :key="idx">{{ step }}</li>
          </ol>

          <div class="controls">
            <div class="preset-row">
              <button
                v-for="preset in activeGuide.presets"
                :key="preset.name"
                class="btn-preset"
                @click="applyPreset(preset)"
              >
                {{ preset.name }}
              </button>
            </div>

            <label class="slider-item">
              <span>柱长 L：<strong>{{ columnLengthM }} m</strong></span>
              <input v-model.number="columnLengthM" type="range" min="10" max="60" step="5" @input="runPreview" />
            </label>

            <label class="slider-item">
              <span>载气线速度 u：<strong>{{ linearVelocityCmS }} cm/s</strong></span>
              <input v-model.number="linearVelocityCmS" type="range" min="10" max="80" step="2" @input="runPreview" />
            </label>

            <label class="slider-item">
              <span>检测器：<strong>{{ detectorType }}</strong></span>
              <select v-model="detectorType" @change="runPreview">
                <option value="TCD">TCD（浓度型）</option>
                <option value="FID">FID（质量型）</option>
              </select>
            </label>
          </div>
        </div>

        <div class="chart-panel">
          <ChromatogramChart
            :primary="previewRun"
            :secondary="null"
            :live-preview-active="previewBusy"
          />
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import ChromatogramChart from '../components/ChromatogramChart.vue'
import type { DetectorType, RunEntry, SimulationInput, SimulationResult } from '../types/gc'

interface TeachingLab {
  id: string
  code: string
  title: string
  goal: string
  engine_capability: string
  doc_path: string
  estimated_steps: number
}

interface ProgressSummary {
  lab_id: string
  status: 'not_started' | 'started' | 'completed'
  updated_at?: string
}

interface LabPreset {
  name: string
  columnLengthM: number
  linearVelocityCmS: number
  detectorType: DetectorType
}

const labs = ref<TeachingLab[]>([])
const progressMap = ref<Record<string, ProgressSummary>>({})
const selectedLab = ref<TeachingLab | null>(null)
const errorMsg = ref('')
const saving = ref(false)
const previewBusy = ref(false)

const columnLengthM = ref(30)
const linearVelocityCmS = ref(30)
const detectorType = ref<DetectorType>('TCD')

const previewRun = ref<RunEntry | null>(null)

const guides: Record<string, { steps: string[]; presets: LabPreset[] }> = {
  't1-1-dead-time': {
    steps: [
      '先预测：载气线速度从 30 cm/s 翻倍到 60 cm/s 时，tM、tR 与 k\' 如何变化？',
      '拖动线速度滑杆至 60 cm/s，观察峰整体左移但保留比 k\' 保持不变。',
      '再将柱长从 30 m 调至 60 m，核对 tM 与 tR 同步翻倍。',
    ],
    presets: [
      { name: '标准 30 m / 30 cm/s', columnLengthM: 30, linearVelocityCmS: 30, detectorType: 'TCD' },
      { name: '双倍流速 60 cm/s', columnLengthM: 30, linearVelocityCmS: 60, detectorType: 'TCD' },
    ],
  },
  't1-2-van-deemter': {
    steps: [
      '先预测：线速度从 10 cm/s 扫到 80 cm/s，峰宽是单调变窄还是先变窄再变宽？',
      '依次拖动线速度至 10、32、80 cm/s，观察等温最佳线速度附近峰形最尖锐。',
    ],
    presets: [
      { name: '低速 B/u 主导 (12 cm/s)', columnLengthM: 30, linearVelocityCmS: 12, detectorType: 'TCD' },
      { name: '最佳线速度附近 (32 cm/s)', columnLengthM: 30, linearVelocityCmS: 32, detectorType: 'TCD' },
      { name: '高速 Cu 主导 (75 cm/s)', columnLengthM: 30, linearVelocityCmS: 75, detectorType: 'TCD' },
    ],
  },
  't1-3-resolution': {
    steps: [
      '先预测：增大柱长（提高 N）与改变固定相选择性 α，哪项对 Rs 提升更大？',
      '切换 30 m 与 60 m 预设，观察 Rs 仅按 √N 缓慢增加而分析时间翻倍。',
    ],
    presets: [
      { name: '基准 30 m 柱', columnLengthM: 30, linearVelocityCmS: 30, detectorType: 'TCD' },
      { name: '加长 60 m 柱 (2N)', columnLengthM: 60, linearVelocityCmS: 30, detectorType: 'TCD' },
    ],
  },
  't1-4-column-selection': {
    steps: [
      '对比短柱快速分析与长柱高柱效，权衡分离度 Rs 与分析时间代价。',
      '观察柱长变化对最晚出峰时间的影响。',
    ],
    presets: [
      { name: '短柱快检 (15 m)', columnLengthM: 15, linearVelocityCmS: 40, detectorType: 'TCD' },
      { name: '长柱高分离 (60 m)', columnLengthM: 60, linearVelocityCmS: 30, detectorType: 'TCD' },
    ],
  },
  't1-5-detectors': {
    steps: [
      '先预测：切换到 FID 后，对无机气体（如 N2）与烃类的响应有何不同？',
      '在 TCD（浓度型）与 FID（质量型）之间切换并拖动流速滑杆，对比峰面积变化。',
    ],
    presets: [
      { name: 'TCD 浓度型', columnLengthM: 30, linearVelocityCmS: 30, detectorType: 'TCD' },
      { name: 'FID 质量型', columnLengthM: 30, linearVelocityCmS: 30, detectorType: 'FID' },
    ],
  },
  't1-6-pressure-correction': {
    steps: [
      '理解 James-Martin 修正因子 j 随压比 P=Pi/Po 增大而减小的规律。',
      '思考 P=1（Pi=Po）无压降边界时 j=1 的物理含义。',
    ],
    presets: [
      { name: '常规柱压 (30 m)', columnLengthM: 30, linearVelocityCmS: 30, detectorType: 'TCD' },
      { name: '高柱阻长柱 (60 m)', columnLengthM: 60, linearVelocityCmS: 24, detectorType: 'TCD' },
    ],
  },
}

const activeGuide = computed(() => {
  if (!selectedLab.value) {
    return { steps: [], presets: [] }
  }
  return guides[selectedLab.value.id] ?? { steps: [], presets: [] }
})

function statusOf(labId: string): 'not_started' | 'started' | 'completed' {
  return progressMap.value[labId]?.status ?? 'not_started'
}

function statusLabel(st: string): string {
  if (st === 'completed') return '已完成'
  if (st === 'started') return '进行中'
  return '未开始'
}

function buildSimulationInput(): SimulationInput {
  const velocityMps = Math.max(linearVelocityCmS.value / 100.0, 0.05)
  const deadTimeS = columnLengthM.value / velocityMps
  const endTimeS = Math.max(400, Math.ceil(deadTimeS * 4.5))
  return {
    column: {
      column_length_m: columnLengthM.value,
      inner_diameter_m: 0.00025,
      linear_velocity_m_s: velocityMps,
      van_deemter_a_m: 0.0001,
      van_deemter_b_m2_s: 4.0e-5,
      van_deemter_c_s: 4.0e-4,
      flow_mode: 1,
    },
    carrier: {
      name: 'He',
      molar_mass_kg_mol: 0.0040026,
      thermal_cond_w_m_k: 0.1513,
      carrier_mass_flow_kg_s: 1.5e-6,
      temperature_mode: 'isothermal',
      column_temperature_k: 353.15,
    },
    components: [
      {
        name: '甲烷 (CH4)',
        capacity_factor: 1.2,
        peak_area_mole_fraction_s: 0.02,
        molar_mass_kg_mol: 0.01604,
        thermal_cond_w_m_k: 0.034,
        effective_carbon_number: 1.0,
      },
      {
        name: '乙烷 (C2H6)',
        capacity_factor: 2.0,
        peak_area_mole_fraction_s: 0.025,
        molar_mass_kg_mol: 0.03007,
        thermal_cond_w_m_k: 0.021,
        effective_carbon_number: 2.0,
      },
    ],
    sampling: {
      start_time_s: 0,
      end_time_s: endTimeS,
      sample_interval_s: 0.1,
      noise_stddev_signal: 0,
      random_seed: 42,
    },
    detector: {
      type: detectorType.value,
      time_constant_tau_s: 0.2,
      tcd_sensitivity_per_w_m_k: 1.0,
      baseline_offset_mol_mol: 0,
      baseline_drift_mol_mol_per_s: 0,
      saturation_limit_mol_mol: 1.0,
      fid_carbon_factor_per_ecn: 1.0,
      baseline_offset_kg_s: 0,
      baseline_drift_kg_s_per_s: 0,
      saturation_limit_kg_s: 1.0,
    },
  }
}

async function fetchLabsAndProgress() {
  errorMsg.value = ''
  try {
    const [labsRes, progRes] = await Promise.all([
      fetch('/api/v1/teaching/labs'),
      fetch('/api/v1/teaching/progress'),
    ])
    const labsJson = await labsRes.json()
    const progJson = await progRes.json()
    if (labsJson.ok && Array.isArray(labsJson.data?.items)) {
      labs.value = labsJson.data.items
    }
    if (progJson.ok && Array.isArray(progJson.data?.items)) {
      const next: Record<string, ProgressSummary> = {}
      for (const item of progJson.data.items) {
        next[item.lab_id] = item
      }
      progressMap.value = next
    }
  } catch (err) {
    errorMsg.value = `加载教学实验失败：${err instanceof Error ? err.message : String(err)}`
  }
}

async function recordProgress(labId: string, status: 'started' | 'completed') {
  saving.value = true
  errorMsg.value = ''
  try {
    const res = await fetch('/api/v1/teaching/progress', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ lab_id: labId, status }),
    })
    const json = await res.json()
    if (!res.ok || !json.ok) {
      errorMsg.value = json.error?.message || '保存学习进度失败'
      return
    }
    progressMap.value[labId] = {
      lab_id: labId,
      status: json.data.status,
      updated_at: json.data.created_at,
    }
  } finally {
    saving.value = false
  }
}

async function selectLab(lab: TeachingLab) {
  selectedLab.value = lab
  if (statusOf(lab.id) === 'not_started') {
    await recordProgress(lab.id, 'started')
  }
  const preset = guides[lab.id]?.presets?.[0]
  if (preset) {
    applyPreset(preset)
  } else {
    await runPreview()
  }
}

function applyPreset(preset: LabPreset) {
  columnLengthM.value = preset.columnLengthM
  linearVelocityCmS.value = preset.linearVelocityCmS
  detectorType.value = preset.detectorType
  void runPreview()
}

async function markCompleted(labId: string) {
  await recordProgress(labId, 'completed')
}

async function runPreview() {
  previewBusy.value = true
  errorMsg.value = ''
  const payload = buildSimulationInput()
  try {
    const res = await fetch('/api/v1/simulation/preview', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    })
    const json = await res.json().catch(() => null)
    if (!res.ok || !json?.ok || !json?.data) {
      errorMsg.value = json?.error?.message || `仿真预览失败（HTTP ${res.status}）`
      return
    }
    const result = json.data as SimulationResult
    previewRun.value = {
      label: selectedLab.value ? `${selectedLab.value.code} 实时预览` : '引导实验预览',
      persisted: false,
      result,
      input: payload,
      timestamp: new Date().toLocaleTimeString(),
    }
  } catch (err) {
    errorMsg.value = `仿真预览请求异常：${err instanceof Error ? err.message : String(err)}`
  } finally {
    previewBusy.value = false
  }
}

onMounted(() => {
  void fetchLabsAndProgress()
})
</script>

<style scoped>
.teaching-page {
  padding: 20px;
  max-width: 1200px;
  margin: 0 auto;
}
.teaching-header h1 {
  margin: 0 0 6px;
  font-size: 22px;
}
.subtitle {
  margin: 0 0 16px;
  color: #555;
}
.error-banner {
  background: #fee2e2;
  color: #991b1b;
  padding: 10px 14px;
  border-radius: 6px;
  margin-bottom: 16px;
}
.lab-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 14px;
  margin-bottom: 24px;
}
.lab-card {
  border: 1px solid #d1d5db;
  border-radius: 8px;
  padding: 14px;
  cursor: pointer;
  background: #fff;
}
.lab-card.active {
  border-color: #2563eb;
  box-shadow: 0 0 0 2px rgba(37, 99, 235, 0.15);
}
.lab-card-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 6px;
}
.lab-code {
  font-weight: 700;
  color: #1d4ed8;
}
.status-badge {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 999px;
}
.status-badge.not_started {
  background: #f3f4f6;
  color: #4b5563;
}
.status-badge.started {
  background: #fef3c7;
  color: #92400e;
}
.status-badge.completed {
  background: #dcfce7;
  color: #166534;
}
.lab-goal {
  font-size: 13px;
  color: #374151;
  min-height: 36px;
}
.lab-meta {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  color: #6b7280;
}
.lab-workspace {
  border: 1px solid #d1d5db;
  border-radius: 8px;
  padding: 16px;
  background: #fff;
}
.workspace-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 14px;
}
.btn-complete {
  padding: 8px 16px;
  background: #16a34a;
  color: #fff;
  border: none;
  border-radius: 6px;
  cursor: pointer;
}
.workspace-body {
  display: grid;
  grid-template-columns: 360px 1fr;
  gap: 16px;
}
.controls {
  margin-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.preset-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.btn-preset {
  padding: 4px 10px;
  border: 1px solid #93c5fd;
  background: #eff6ff;
  border-radius: 4px;
  cursor: pointer;
}
.slider-item {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 13px;
}
</style>
