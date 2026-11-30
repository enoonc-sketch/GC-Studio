<script setup lang="ts">
import { onMounted, ref } from 'vue';
import {
  ApiClientError,
  createExperiment,
  getEngineStatus,
  getExperiment,
  getHealth,
  getSimulationRun,
  listExperiments,
  previewSimulation,
  runSimulation,
} from '../api/client';
import ChromatogramChart from '../components/ChromatogramChart.vue';
import ComparisonPanel from '../components/ComparisonPanel.vue';
import type {
  EngineStatus,
  Experiment,
  ModelScope,
  RunEntry,
  SimulationInput,
} from '../types/gc';
import {
  cloneInput,
  createDefaultSimulationInput,
  validateSimulationInput,
} from '../utils/validation';

const appVersion = ref('0.1.0');
const backendOnline = ref(false);
const engineStatus = ref<EngineStatus | null>(null);

const experiments = ref<Experiment[]>([]);
const activeExperimentId = ref<string>('');
const expName = ref('Isothermal C1-C3 Baseline');
const expDescription = ref('30m 毛细管柱等温基线实验（P1 描述性仿真）');

// B2.1/B2.2 design decision:
// In V1.0 slim P1, the backend always executes the full M0 -> M1 -> M2 pipeline.
// Model scope is displayed as a read-only annotation and does NOT truncate backend stages.
const modelScope: ModelScope = 'M0-M1-M2';

const form = ref<SimulationInput>(createDefaultSimulationInput());
const busy = ref(false);
const statusMessage = ref('');
const errorBanner = ref('');

const runHistory = ref<RunEntry[]>([]);
const primaryRun = ref<RunEntry | null>(null);
const secondaryRun = ref<RunEntry | null>(null);

async function refreshSystemStatus() {
  try {
    const h = await getHealth();
    appVersion.value = h.app_version;
    backendOnline.value = true;
    engineStatus.value = await getEngineStatus();
  } catch {
    backendOnline.value = false;
  }
}

async function refreshExperiments() {
  try {
    const res = await listExperiments();
    experiments.value = res.items;
  } catch (err) {
    formatError(err);
  }
}

function formatError(err: unknown) {
  if (err instanceof ApiClientError) {
    errorBanner.value = `[${err.code}] ${err.message}${err.requestId ? ` (request_id: ${err.requestId})` : ''}`;
  } else if (err instanceof Error) {
    errorBanner.value = err.message;
  } else {
    errorBanner.value = String(err);
  }
}

function addComponent() {
  form.value.components.push({
    name: `Component ${form.value.components.length + 1}`,
    capacity_factor: 2.0 + form.value.components.length * 0.5,
    peak_area_mole_fraction_s: 0.015,
    molar_mass_kg_mol: 0.05812,
    thermal_cond_w_m_k: 0.016,
    effective_carbon_number: 4.0,
  });
}

function removeComponent(index: number) {
  if (form.value.components.length <= 1) return;
  form.value.components.splice(index, 1);
}

async function handleSaveExperiment() {
  errorBanner.value = '';
  const errs = validateSimulationInput(form.value);
  if (errs.length > 0) {
    errorBanner.value = errs.join('；');
    return;
  }
  if (!expName.value.trim()) {
    errorBanner.value = '实验名称不能为空';
    return;
  }

  busy.value = true;
  try {
    const created = await createExperiment({
      name: expName.value.trim(),
      description: expDescription.value.trim(),
      model_id: modelScope,
      model_version: '1.0.0',
      params_snapshot: cloneInput(form.value),
    });
    activeExperimentId.value = created.id;
    statusMessage.value = `已保存实验：${created.name} (${created.id})`;
    await refreshExperiments();
  } catch (err) {
    formatError(err);
  } finally {
    busy.value = false;
  }
}

async function handleLoadExperiment(id: string) {
  if (!id) return;
  errorBanner.value = '';
  busy.value = true;
  try {
    const exp = await getExperiment(id);
    activeExperimentId.value = exp.id;
    expName.value = exp.name;
    expDescription.value = exp.description;
    if (exp.params_snapshot && exp.params_snapshot.column) {
      form.value = cloneInput(exp.params_snapshot);
    }
    statusMessage.value = `已加载实验快照：${exp.name} (${exp.id})`;
  } catch (err) {
    formatError(err);
  } finally {
    busy.value = false;
  }
}

async function handlePreview() {
  errorBanner.value = '';
  const errs = validateSimulationInput(form.value);
  if (errs.length > 0) {
    errorBanner.value = errs.join('；');
    return;
  }

  busy.value = true;
  try {
    const res = await previewSimulation(form.value);
    const entry: RunEntry = {
      label: `Preview #${runHistory.value.length + 1}`,
      persisted: false,
      result: res,
      input: cloneInput(form.value),
      timestamp: new Date().toLocaleTimeString(),
    };
    runHistory.value.unshift(entry);
    primaryRun.value = entry;
    statusMessage.value = `预览计算完成（未持久化，共 ${res.time_s.length} 个采样点）`;
  } catch (err) {
    formatError(err);
  } finally {
    busy.value = false;
  }
}

async function handleRunPersisted() {
  errorBanner.value = '';
  const errs = validateSimulationInput(form.value);
  if (errs.length > 0) {
    errorBanner.value = errs.join('；');
    return;
  }

  busy.value = true;
  try {
    if (!activeExperimentId.value) {
      const created = await createExperiment({
        name: expName.value.trim() || 'Untitled Experiment',
        description: expDescription.value.trim(),
        model_id: modelScope,
        model_version: '1.0.0',
        params_snapshot: cloneInput(form.value),
      });
      activeExperimentId.value = created.id;
      await refreshExperiments();
    }

    const { run, result } = await runSimulation(activeExperimentId.value, form.value);
    const verifiedRun = await getSimulationRun(run.id);

    const entry: RunEntry = {
      label: `Run ${verifiedRun.id.slice(0, 10)}`,
      persisted: true,
      run: verifiedRun,
      result,
      input: cloneInput(form.value),
      timestamp: new Date().toLocaleTimeString(),
    };
    runHistory.value.unshift(entry);
    if (primaryRun.value) {
      secondaryRun.value = primaryRun.value;
    }
    primaryRun.value = entry;
    statusMessage.value = `仿真运行已持久化：${verifiedRun.id}（状态：${verifiedRun.status}，不覆盖历史记录）`;
  } catch (err) {
    formatError(err);
  } finally {
    busy.value = false;
  }
}

function setAsPrimary(entry: RunEntry) {
  primaryRun.value = entry;
}

function setAsSecondary(entry: RunEntry) {
  secondaryRun.value = entry;
}

onMounted(async () => {
  await refreshSystemStatus();
  await refreshExperiments();
});
</script>

<template>
  <div class="editor-shell">
    <header class="topbar">
      <div class="brand">
        <h1>GC Studio 实验编辑器</h1>
        <span class="ver">v{{ appVersion }}</span>
      </div>
      <div class="status-group">
        <span class="status-pill" :class="backendOnline ? 'pill-ok' : 'pill-warn'">
          后端：{{ backendOnline ? '在线 (127.0.0.1)' : '离线' }}
        </span>
        <span class="status-pill" :class="engineStatus?.loaded ? 'pill-ok' : 'pill-warn'">
          C++ 引擎：{{ engineStatus?.loaded ? `已加载 (${engineStatus.version})` : `未加载 (${engineStatus?.last_error_code ?? 'N/A'})` }}
        </span>
      </div>
    </header>

    <div v-if="errorBanner" class="banner banner-error">
      <strong>错误：</strong>{{ errorBanner }}
    </div>
    <div v-if="statusMessage" class="banner banner-info">
      <strong>状态：</strong>{{ statusMessage }}
    </div>

    <div class="workspace">
      <aside class="panel-left">
        <section class="card">
          <h2>1. 实验与模型范围（P1 描述性仿真）</h2>
          <div class="field-row">
            <label>加载已有实验</label>
            <select
              :value="activeExperimentId"
              @change="handleLoadExperiment(($event.target as HTMLSelectElement).value)"
            >
              <option value="">-- 新建实验 --</option>
              <option v-for="exp in experiments" :key="exp.id" :value="exp.id">
                {{ exp.name }} ({{ exp.id }})
              </option>
            </select>
          </div>
          <div class="field-row">
            <label>实验名称</label>
            <input v-model="expName" type="text" />
          </div>
          <div class="field-row">
            <label>实验说明</label>
            <input v-model="expDescription" type="text" />
          </div>
          <div class="field-row">
            <label>当前仿真链路（只读标注，不裁剪）</label>
            <input :value="`${modelScope}（等温经典公式 + 高斯峰 + TCD/FID 简化检测器）`" type="text" readonly />
          </div>
          <p class="scope-note">
            P1 约束：k' 为描述性输入（非预测）；Van Deemter 仅适用于等温；死时间采用简化式 tM = L/u。
          </p>
        </section>

        <section class="card">
          <h2>2. 色谱柱与载气（SI 单位）</h2>
          <div class="grid-2">
            <label>柱长 column_length_m (m)<input v-model.number="form.column.column_length_m" type="number" step="any" /></label>
            <label>线速度 linear_velocity_m_s (m/s)<input v-model.number="form.column.linear_velocity_m_s" type="number" step="any" /></label>
            <label>Van Deemter A (m)<input v-model.number="form.column.van_deemter_a_m" type="number" step="any" /></label>
            <label>Van Deemter B (m²/s)<input v-model.number="form.column.van_deemter_b_m2_s" type="number" step="any" /></label>
            <label>Van Deemter C (s)<input v-model.number="form.column.van_deemter_c_s" type="number" step="any" /></label>
            <label>
              流控模式 flow_mode
              <select v-model.number="form.column.flow_mode">
                <option :value="1">恒流 (constant_flow)</option>
                <option :value="2">恒压 (constant_pressure)</option>
              </select>
            </label>
            <label>载气名称<input v-model="form.carrier.name" type="text" /></label>
            <label>载气摩尔质量 (kg/mol)<input v-model.number="form.carrier.molar_mass_kg_mol" type="number" step="any" /></label>
            <label>柱温 column_temperature_k (K)<input v-model.number="form.carrier.column_temperature_k" type="number" step="any" /></label>
            <label>
              温控模式（P1 仅等温）
              <select v-model="form.carrier.temperature_mode" disabled>
                <option value="isothermal">等温 (isothermal)</option>
              </select>
            </label>
          </div>
        </section>

        <section class="card">
          <h2>3. 检测器（TCD / FID 严格分离，无共用 Si）</h2>
          <div class="field-row">
            <label>检测器类型</label>
            <select v-model="form.detector.type">
              <option value="TCD">TCD（浓度型，mol/mol）</option>
              <option value="FID">FID（质量型，kg/s）</option>
            </select>
          </div>
          <div class="grid-2">
            <label>一阶滞后 tau_s (s)<input v-model.number="form.detector.time_constant_tau_s" type="number" step="any" /></label>
            <template v-if="form.detector.type === 'TCD'">
              <label>载气热导率 (W/(m·K))<input v-model.number="form.carrier.thermal_cond_w_m_k" type="number" step="any" /></label>
              <label>TCD 灵敏度 ((m·K)/W)<input v-model.number="form.detector.tcd_sensitivity_per_w_m_k" type="number" step="any" /></label>
              <label>基线偏置 (mol/mol)<input v-model.number="form.detector.baseline_offset_mol_mol" type="number" step="any" /></label>
              <label>基线漂移 (mol/(mol·s))<input v-model.number="form.detector.baseline_drift_mol_mol_per_s" type="number" step="any" /></label>
              <label>饱和上限 (mol/mol)<input v-model.number="form.detector.saturation_limit_mol_mol" type="number" step="any" /></label>
            </template>
            <template v-else>
              <label>载气质量流 (kg/s)<input v-model.number="form.carrier.carrier_mass_flow_kg_s" type="number" step="any" /></label>
              <label>FID 碳响应系数 (/ECN)<input v-model.number="form.detector.fid_carbon_factor_per_ecn" type="number" step="any" /></label>
              <label>基线偏置 (kg/s)<input v-model.number="form.detector.baseline_offset_kg_s" type="number" step="any" /></label>
              <label>基线漂移 (kg/s²)<input v-model.number="form.detector.baseline_drift_kg_s_per_s" type="number" step="any" /></label>
              <label>饱和上限 (kg/s)<input v-model.number="form.detector.saturation_limit_kg_s" type="number" step="any" /></label>
            </template>
          </div>
        </section>

        <section class="card">
          <h2>4. 采样与随机种子（SI 单位）</h2>
          <div class="grid-2">
            <label>起始时间 start_time_s (s)<input v-model.number="form.sampling.start_time_s" type="number" step="any" /></label>
            <label>结束时间 end_time_s (s)<input v-model.number="form.sampling.end_time_s" type="number" step="any" /></label>
            <label>采样间隔 sample_interval_s (s)<input v-model.number="form.sampling.sample_interval_s" type="number" step="any" /></label>
            <label>白噪声标准差<input v-model.number="form.sampling.noise_stddev_signal" type="number" step="any" /></label>
            <label>随机种子 random_seed<input v-model.number="form.sampling.random_seed" type="number" step="1" /></label>
          </div>
        </section>

        <section class="card">
          <div class="card-title-row">
            <h2>5. 组分列表（SI 单位）</h2>
            <button type="button" class="btn-secondary" @click="addComponent">+ 添加组分</button>
          </div>
          <div v-for="(comp, idx) in form.components" :key="idx" class="comp-box">
            <div class="comp-head">
              <strong>组分 #{{ idx + 1 }}</strong>
              <button
                type="button"
                class="btn-link"
                :disabled="form.components.length <= 1"
                @click="removeComponent(idx)"
              >
                移除
              </button>
            </div>
            <div class="grid-2">
              <label>名称<input v-model="comp.name" type="text" /></label>
              <label>容量因子 k' (输入)<input v-model.number="comp.capacity_factor" type="number" step="any" /></label>
              <label>峰面积 (mol/mol·s)<input v-model.number="comp.peak_area_mole_fraction_s" type="number" step="any" /></label>
              <label>摩尔质量 (kg/mol)<input v-model.number="comp.molar_mass_kg_mol" type="number" step="any" /></label>
              <label v-if="form.detector.type === 'TCD'">
                热导率 (W/(m·K))<input v-model.number="comp.thermal_cond_w_m_k" type="number" step="any" />
              </label>
              <label v-else>
                有效碳数 ECN<input v-model.number="comp.effective_carbon_number" type="number" step="any" />
              </label>
            </div>
          </div>
        </section>
      </aside>

      <main class="panel-right">
        <div class="action-bar">
          <button type="button" class="btn-secondary" :disabled="busy" @click="handlePreview">
            预览计算（不落库）
          </button>
          <button type="button" class="btn-secondary" :disabled="busy" @click="handleSaveExperiment">
            保存实验快照
          </button>
          <button type="button" class="btn-primary" :disabled="busy" @click="handleRunPersisted">
            运行并持久化（可重开复算）
          </button>
        </div>

        <ChromatogramChart :primary="primaryRun" :secondary="secondaryRun" />

        <ComparisonPanel :primary="primaryRun" :secondary="secondaryRun" />

        <section class="card">
          <h2>运行历史（选择 Run A / Run B 叠加对比）</h2>
          <div v-if="runHistory.length === 0" class="empty-note">尚无本次会话运行记录。</div>
          <table v-else class="history-table">
            <thead>
              <tr>
                <th>标签</th>
                <th>时间</th>
                <th>检测器</th>
                <th>持久化状态</th>
                <th>校验和 (前 12 位)</th>
                <th>对比选择</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(item, idx) in runHistory" :key="idx">
                <td>{{ item.label }}</td>
                <td>{{ item.timestamp }}</td>
                <td>{{ item.result.detector_type }}</td>
                <td>{{ item.persisted ? `已落库 (${item.run?.status})` : '仅预览' }}</td>
                <td><code>{{ item.result.result_checksum.slice(0, 12) }}</code></td>
                <td>
                  <button type="button" class="btn-tiny" @click="setAsPrimary(item)">设为 Run A</button>
                  <button type="button" class="btn-tiny" @click="setAsSecondary(item)">设为 Run B</button>
                </td>
              </tr>
            </tbody>
          </table>
        </section>
      </main>
    </div>
  </div>
</template>

<style scoped>
.editor-shell {
  min-height: 100vh;
  background: #f3f4f6;
  color: #111827;
}

.topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 20px;
  background: #ffffff;
  border-bottom: 1px solid #d1d5db;
}

.brand {
  display: flex;
  align-items: baseline;
  gap: 10px;
}

.brand h1 {
  margin: 0;
  font-size: 18px;
}

.ver {
  font-size: 12px;
  color: #4b5563;
}

.status-group {
  display: flex;
  gap: 8px;
}

.status-pill {
  font-size: 12px;
  padding: 4px 10px;
  border-radius: 4px;
  font-weight: 600;
}

.pill-ok {
  background: #ecfdf5;
  color: #065f46;
  border: 1px solid #a7f3d0;
}

.pill-warn {
  background: #fef3c7;
  color: #92400e;
  border: 1px solid #fcd34d;
}

.banner {
  margin: 10px 20px 0;
  padding: 8px 12px;
  border-radius: 6px;
  font-size: 13px;
}

.banner-error {
  background: #fef2f2;
  color: #991b1b;
  border: 1px solid #fecaca;
}

.banner-info {
  background: #eff6ff;
  color: #1e40af;
  border: 1px solid #bfdbfe;
}

.workspace {
  display: grid;
  grid-template-columns: 440px 1fr;
  gap: 16px;
  padding: 16px 20px 24px;
}

.panel-left,
.panel-right {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.card {
  background: #ffffff;
  border: 1px solid #d1d5db;
  border-radius: 6px;
  padding: 12px 14px;
}

.card h2 {
  margin: 0 0 10px;
  font-size: 14px;
  color: #111827;
}

.card-title-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}

.card-title-row h2 {
  margin: 0;
}

.field-row {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-bottom: 8px;
  font-size: 12px;
}

.grid-2 {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}

.grid-2 label {
  display: flex;
  flex-direction: column;
  gap: 3px;
  font-size: 12px;
  color: #374151;
}

input,
select {
  padding: 5px 8px;
  border: 1px solid #9ca3af;
  border-radius: 4px;
  font-size: 12px;
  color: #111827;
  background: #ffffff;
}

input[readonly] {
  background: #f9fafb;
  color: #4b5563;
}

.scope-note {
  margin: 6px 0 0;
  font-size: 11px;
  color: #4b5563;
}

.comp-box {
  border: 1px solid #e5e7eb;
  border-radius: 4px;
  padding: 8px;
  margin-bottom: 8px;
  background: #f9fafb;
}

.comp-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 6px;
  font-size: 12px;
}

.action-bar {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
}

.btn-primary,
.btn-secondary,
.btn-tiny,
.btn-link {
  cursor: pointer;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 600;
}

.btn-primary {
  background: #1d4ed8;
  color: #ffffff;
  border: 1px solid #1e40af;
  padding: 7px 14px;
}

.btn-secondary {
  background: #ffffff;
  color: #111827;
  border: 1px solid #9ca3af;
  padding: 7px 14px;
}

.btn-tiny {
  background: #f3f4f6;
  color: #111827;
  border: 1px solid #d1d5db;
  padding: 3px 6px;
  margin-right: 4px;
}

.btn-link {
  background: transparent;
  border: none;
  color: #dc2626;
}

.history-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}

.history-table th,
.history-table td {
  border: 1px solid #e5e7eb;
  padding: 6px 8px;
  text-align: left;
}

.history-table th {
  background: #f9fafb;
}

.empty-note {
  font-size: 12px;
  color: #6b7280;
}
</style>
