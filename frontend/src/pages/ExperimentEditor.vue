<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import {
  ApiClientError,
  compareColumns,
  createExperiment,
  getEngineStatus,
  getExperiment,
  getHealth,
  getSimulationRun,
  listColumns,
  listExperiments,
  previewSimulation,
  runSimulation,
} from '../api/client';
import ChromatogramChart from '../components/ChromatogramChart.vue';
import ColumnSelectorCards from '../components/ColumnSelectorCards.vue';
import CompareCharts from '../components/CompareCharts.vue';
import ComparisonPanel from '../components/ComparisonPanel.vue';
import {
  COMPOUND_CATALOG,
  type CatalogCompound,
  type CompoundCategory,
} from '../data/compoundCatalog';
import { PRESET_SCENARIOS, type PresetScenario } from '../data/presets';
import type {
  ColumnComparisonItem,
  ColumnRecord,
  EngineStatus,
  Experiment,
  ModelScope,
  RunEntry,
  SimulationInput,
} from '../types/gc';
import {
  celsiusToKelvin,
  checkCelsiusField,
  checkNonNegField,
  checkPositiveField,
  cmPerSecToMps,
  kelvinToCelsius,
  metersToMm,
  metersToUm,
  mlPerMinToVelocityMps,
  mpsToCmPerSec,
  umToMeters,
  velocityMpsToMlPerMin,
} from '../utils/units';
import {
  cloneInput,
  createDefaultSimulationInput,
  validateSimulationInput,
} from '../utils/validation';

const appVersion = ref('0.1.0');
const backendOnline = ref(false);
const engineStatus = ref<EngineStatus | null>(null);

const columns = ref<ColumnRecord[]>([]);
const selectedColumnId = ref<string>('col-04');
const compareSelectedIds = ref<string[]>(['col-31', 'col-32']);
const compareItems = ref<ColumnComparisonItem[]>([]);

const maxCompareCount = computed(() => Math.max(columns.value.length, 32));

const experiments = ref<Experiment[]>([]);
const activeExperimentId = ref<string>('');
const expName = ref('TCD vs FID 对照基线');
const expDescription = ref('30 m × 0.25 mm 毛细管柱等温基线实验（P1 描述性仿真）');

const modelScope: ModelScope = 'M0-M1-M2';

const form = ref<SimulationInput>(createDefaultSimulationInput());
const busy = ref(false);
const livePreviewBusy = ref(false);
const statusMessage = ref('');
const errorBanner = ref('');

const runHistory = ref<RunEntry[]>([]);
const primaryRun = ref<RunEntry | null>(null);
const secondaryRun = ref<RunEntry | null>(null);

const selectedCategory = ref<CompoundCategory | '全部'>('全部');
const selectedCatalogId = ref<string>(COMPOUND_CATALOG[0].id);
const customOpen = ref(false);
const customName = ref('');
const customMolarMass = ref(0.05812);
const customThermalCond = ref(0.016);
const customEcn = ref(4.0);

const carrierViscosityPaS = ref(2.3e-5);
const outletPressurePa = ref(101325.0);

const boundaryNotice = ref('');

let debounceTimer: ReturnType<typeof setTimeout> | null = null;
let previewSeq = 0;

const rules = {
  expName: {
    example: '等温烃类分离基线',
    hint: '实验名称（示例 等温烃类分离基线）：用于标识和检索已保存实验；正确范围：1～200 个字符的非空文本',
    validate: (v: string) =>
      v.trim().length === 0
        ? '实验名称不能为空：保存或运行持久化实验需要名称用于识别；请填如 等温烃类分离基线'
        : null,
  },
  columnLengthM: checkPositiveField(
    '柱长',
    'm',
    '30',
    '柱长是物理长度，零或负值无意义，且死时间 tM=L/u 无法计算',
    '1～150 m（滑杆范围 5～100 m）',
  ),
  innerDiameterMm: checkPositiveField(
    '柱内径',
    'mm',
    '0.25',
    '毛细管内径决定截面积 A=π(dc/2)²，用于 mL/min 与 cm/s 流速互换及压降计算',
    '0.05～1.00 mm（滑杆范围 0.10～0.53 mm）',
  ),
  flowMlMin: checkPositiveField(
    '体积流量',
    'mL/min',
    '0.88',
    '色谱常用体积流量，与柱内径共同决定线速度（F = u·π·(dc/2)²）；零或负流量无物理意义',
    '0.1～15.0 mL/min',
  ),
  velocityCmSec: checkPositiveField(
    '线速度',
    'cm/s',
    '30',
    '载气线速度（0.3 m/s = 30 cm/s），零或负值会导致死时间 tM=L/u 无法计算',
    '5～120 cm/s',
  ),
  tempC: checkCelsiusField(
    '柱温',
    '100',
    '开尔文零度是绝对零度（-273.15 °C），低于该值在热力学上不存在；支持零下摄氏度输入',
    '大于 -273.15 °C（滑杆范围 -40～320 °C）',
  ),
  kPrime: checkNonNegField(
    "容量因子 k'",
    '无量纲',
    '1.5',
    "k' 是分配比，负值不存在且 tR=tM(1+k') 会算出比死时间还短的保留时间",
    '0.0～20.0（滑杆范围 0.0～15.0）',
  ),
  peakArea: checkNonNegField(
    '峰面积',
    'mol/mol·s',
    '0.02',
    '峰面积代表组分进样总量，负面积没有物理意义',
    '0.0～1.0（滑杆范围 0.0～0.2）',
  ),
  startTimeS: checkNonNegField(
    '起始时间',
    's',
    '0',
    '采样起点时间，负值通常无物理意义',
    '>= 0 s',
  ),
  endTimeS: checkPositiveField(
    '结束时间',
    's',
    '400',
    '采样终点时间，必须大于起始时间才能形成有效采样窗口',
    '> 起始时间',
  ),
  sampleIntervalS: checkPositiveField(
    '采样间隔',
    's',
    '0.075',
    '采样时间步长，过粗（> σ/5）会导致峰形失真与积分误差超标',
    '> 0 s 且不超过最窄峰 σ/5（滑杆范围 0.005～0.5 s）',
  ),
  tauS: checkNonNegField(
    '一阶滞后时间常数 tau',
    's',
    '0.2',
    '负时间常数会导致一阶滞后响应 1-exp(-t/tau) 发散失稳',
    '0.0～5.0 s',
  ),
  viscosityPaS: checkPositiveField(
    '载气黏度',
    'Pa·s',
    '0.000023',
    '气体黏度恒为正，零或负值会导致 Hagen-Poiseuille 压降算出非正值',
    '> 0 Pa·s',
  ),
  outletPressurePa: checkPositiveField(
    '柱出口绝对压力',
    'Pa',
    '101325',
    '绝对压力不能为零或负，否则压力比 P=Pi/Po 会除零',
    '> 0 Pa（常压约 101325 Pa）',
  ),
  customMolarMass: checkPositiveField(
    '自定义组分摩尔质量',
    'kg/mol',
    '0.08416',
    '摩尔质量是物质固有质量属性，零或负值不存在且无法完成摩尔/质量分数换算',
    '> 0 kg/mol',
  ),
  customThermalCond: checkPositiveField(
    '自定义组分热导率',
    'W/(m·K)',
    '0.012',
    '热导率须为正，零或负值在 TCD 灵敏度计算中无物理意义',
    '> 0 W/(m·K)',
  ),
  customEcn: checkPositiveField(
    '自定义组分有效碳数 ECN',
    '无量纲',
    '6.0',
    'FID 响应正比于有效碳数，零或负值无法产生有效碳离子化信号',
    '> 0',
  ),
};

const flowMlMin = computed<number>({
  get: () => velocityMpsToMlPerMin(form.value.column.linear_velocity_m_s, form.value.column.inner_diameter_m),
  set: (val: number) => {
    form.value.column.linear_velocity_m_s = mlPerMinToVelocityMps(val, form.value.column.inner_diameter_m);
  },
});

const velocityCmSec = computed<number>({
  get: () => mpsToCmPerSec(form.value.column.linear_velocity_m_s),
  set: (val: number) => {
    form.value.column.linear_velocity_m_s = cmPerSecToMps(val);
  },
});

const innerDiameterMm = computed<number>({
  get: () => metersToMm(form.value.column.inner_diameter_m),
  set: (val: number) => {
    form.value.column.inner_diameter_m = umToMeters(metersToUm(val / 1000));
  },
});

const columnTempC = computed<number>({
  get: () => kelvinToCelsius(form.value.carrier.column_temperature_k),
  set: (val: number) => {
    form.value.carrier.column_temperature_k = celsiusToKelvin(val);
  },
});

const filteredCatalog = computed<CatalogCompound[]>(() => {
  if (selectedCategory.value === '全部') return COMPOUND_CATALOG;
  return COMPOUND_CATALOG.filter((c) => c.category === selectedCategory.value);
});

const categories: Array<CompoundCategory | '全部'> = [
  '全部',
  '正构烷烃 (C1-C18)',
  '烯烃与炔烃',
  '芳香烃',
  '醇类 (羟基)',
  '永久气体',
];

function notifySliderBoundary(name: string, val: number, min: number, max: number) {
  if (val <= min) {
    boundaryNotice.value = `${name} 已达滑杆下限（${min}）：继续减小受限于物理或安全范围，如需更小值可在右侧数字框微调。`;
  } else if (val >= max) {
    boundaryNotice.value = `${name} 已达滑杆上限（${max}）：继续增大受限于滑杆量程，如需更大值可在右侧数字框微调。`;
  } else {
    boundaryNotice.value = '';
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

async function executePreview(isLive: boolean) {
  const errs = validateSimulationInput(form.value);
  if (errs.length > 0) {
    errorBanner.value = errs.join('；');
    return;
  }
  errorBanner.value = '';
  const seq = ++previewSeq;
  if (isLive) livePreviewBusy.value = true;

  try {
    const res = await previewSimulation(form.value);
    if (seq !== previewSeq) return;
    const entry: RunEntry = {
      label: isLive ? '实时预览' : `Preview #${runHistory.value.length + 1}`,
      persisted: false,
      result: res,
      input: cloneInput(form.value),
      timestamp: new Date().toLocaleTimeString(),
    };
    if (!isLive) {
      runHistory.value.unshift(entry);
    }
    primaryRun.value = entry;
  } catch (err) {
    if (seq !== previewSeq) return;
    formatError(err);
  } finally {
    if (seq === previewSeq && isLive) {
      livePreviewBusy.value = false;
    }
  }
}

function scheduleDebouncedPreview() {
  if (debounceTimer) clearTimeout(debounceTimer);
  debounceTimer = setTimeout(() => {
    void executePreview(true);
  }, 200);
}

function flushImmediatePreview() {
  if (debounceTimer) {
    clearTimeout(debounceTimer);
    debounceTimer = null;
  }
  void executePreview(true);
}

function applyPreset(preset: PresetScenario) {
  form.value = cloneInput(preset.input);
  expName.value = preset.name;
  expDescription.value = `${preset.summary}（${preset.basis_note}）`;
  activeExperimentId.value = '';
  boundaryNotice.value = '';
  if (columns.value.some((c) => c.id === preset.preferred_column_id)) {
    selectedColumnId.value = preset.preferred_column_id;
  }
  statusMessage.value = `已切换预设场景：${preset.name}`;
  flushImmediatePreview();
}

function handleSelectColumnCard(col: ColumnRecord) {
  selectedColumnId.value = col.id;
  if (col.length_m != null && col.length_m > 0) {
    form.value.column.column_length_m = col.length_m;
  }
  if (col.inner_diameter_m != null && col.inner_diameter_m > 0) {
    form.value.column.inner_diameter_m = col.inner_diameter_m;
  }
  statusMessage.value = `已选定色谱柱：${col.model_name}（${col.id}）`;
  flushImmediatePreview();
}

function handleToggleCompare(columnId: string) {
  const idx = compareSelectedIds.value.indexOf(columnId);
  if (idx >= 0) {
    compareSelectedIds.value.splice(idx, 1);
  } else if (compareSelectedIds.value.length < maxCompareCount.value) {
    compareSelectedIds.value.push(columnId);
  }
}

function handleAddFromCatalog() {
  const found = COMPOUND_CATALOG.find((c) => c.id === selectedCatalogId.value) ?? filteredCatalog.value[0];
  if (!found) return;
  form.value.components.push({
    name: found.name,
    capacity_factor: 1.0,
    peak_area_mole_fraction_s: 0.02,
    molar_mass_kg_mol: found.molar_mass_kg_mol,
    thermal_cond_w_m_k: found.thermal_cond_w_m_k,
    effective_carbon_number: found.effective_carbon_number,
  });
  statusMessage.value = `已从组分库添加 ${found.name}（物性已自动填入，请用滑杆调整 k'）`;
  scheduleDebouncedPreview();
}

function handleAddCustomComponent() {
  const name = customName.value.trim();
  if (!name) {
    errorBanner.value = '自定义组分名称不能为空：请填写组分名称后再添加；示例：环己烷';
    return;
  }
  const customErr =
    rules.customMolarMass.validate(customMolarMass.value) ??
    rules.customThermalCond.validate(customThermalCond.value) ??
    rules.customEcn.validate(customEcn.value);
  if (customErr) {
    errorBanner.value = customErr;
    return;
  }
  form.value.components.push({
    name,
    capacity_factor: 1.0,
    peak_area_mole_fraction_s: 0.02,
    molar_mass_kg_mol: customMolarMass.value,
    thermal_cond_w_m_k: customThermalCond.value,
    effective_carbon_number: customEcn.value,
  });
  customName.value = '';
  statusMessage.value = `已添加自定义组分 ${name}`;
  scheduleDebouncedPreview();
}

function removeComponent(index: number) {
  if (form.value.components.length <= 1) return;
  form.value.components.splice(index, 1);
  scheduleDebouncedPreview();
}

async function handleCompareColumns() {
  errorBanner.value = '';
  const errs = validateSimulationInput(form.value);
  if (errs.length > 0) {
    errorBanner.value = errs.join('；');
    return;
  }
  if (compareSelectedIds.value.length === 0) {
    errorBanner.value = `请先在下方柱库卡片中勾选至少 1 根候选柱加入比较（1～${maxCompareCount.value} 根）。`;
    return;
  }
  busy.value = true;
  try {
    const res = await compareColumns({
      column_ids: [...compareSelectedIds.value],
      input: cloneInput(form.value),
      pressure: {
        carrier_viscosity_pa_s: carrierViscosityPaS.value,
        outlet_pressure_pa: outletPressurePa.value,
      },
    });
    compareItems.value = res.items;
    statusMessage.value = `已完成 ${res.count} 根候选柱仿真比较（纯计算不落库，按输入顺序展示）`;
  } catch (err) {
    formatError(err);
  } finally {
    busy.value = false;
  }
}

async function handleSaveExperiment() {
  errorBanner.value = '';
  const errs = validateSimulationInput(form.value);
  if (errs.length > 0) {
    errorBanner.value = errs.join('；');
    return;
  }
  if (rules.expName.validate(expName.value)) {
    errorBanner.value = rules.expName.validate(expName.value)!;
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
    const listRes = await listExperiments();
    experiments.value = listRes.items;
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
      const snap = cloneInput(exp.params_snapshot);
      if (!snap.column.inner_diameter_m || snap.column.inner_diameter_m <= 0) {
        snap.column.inner_diameter_m = 0.00025;
      }
      form.value = snap;
    }
    statusMessage.value = `已加载实验快照：${exp.name} (${exp.id})`;
    flushImmediatePreview();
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
        name: expName.value.trim() || '未命名实验',
        description: expDescription.value.trim(),
        model_id: modelScope,
        model_version: '1.0.0',
        params_snapshot: cloneInput(form.value),
      });
      activeExperimentId.value = created.id;
      const listRes = await listExperiments();
      experiments.value = listRes.items;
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
    statusMessage.value = `仿真运行已持久化：${verifiedRun.id}（状态：${verifiedRun.status}，不覆盖原运行记录）`;
  } catch (err) {
    formatError(err);
  } finally {
    busy.value = false;
  }
}

onMounted(async () => {
  try {
    const h = await getHealth();
    appVersion.value = h.app_version;
    backendOnline.value = true;
    engineStatus.value = await getEngineStatus();
  } catch {
    backendOnline.value = false;
  }
  try {
    const [expRes, colRes] = await Promise.all([listExperiments(), listColumns()]);
    experiments.value = expRes.items;
    columns.value = colRes.items;
  } catch (err) {
    formatError(err);
  }
});

onBeforeUnmount(() => {
  if (debounceTimer) clearTimeout(debounceTimer);
});
</script>

<template>
  <div class="editor-shell">
    <header class="topbar">
      <div class="brand">
        <h1>GC Studio 实验编辑器</h1>
        <span class="ver">v{{ appVersion }} · 离线可视化工作台</span>
      </div>
      <div class="status-group">
        <span class="status-pill" :class="backendOnline ? 'pill-ok' : 'pill-warn'">
          后端：{{ backendOnline ? '在线 (127.0.0.1)' : '离线' }}
        </span>
        <span class="status-pill" :class="engineStatus?.loaded ? 'pill-ok' : 'pill-warn'">
          引擎：{{ engineStatus?.loaded ? `已加载 (${engineStatus.version})` : `未加载 (${engineStatus?.last_error_code ?? 'N/A'})` }}
        </span>
      </div>
    </header>

    <div class="gc-error-slot">
      <div v-if="errorBanner" class="banner banner-error">
        <strong>提示：</strong>{{ errorBanner }}
      </div>
    </div>
    <div v-if="boundaryNotice" class="banner banner-boundary">
      <strong>滑杆边界提示：</strong>{{ boundaryNotice }}
    </div>
    <div v-if="statusMessage" class="banner banner-info">
      <strong>状态：</strong>{{ statusMessage }}
    </div>

    <section class="preset-strip">
      <div class="preset-label">一键场景预设：</div>
      <div class="preset-buttons">
        <button
          v-for="p in PRESET_SCENARIOS"
          :key="p.id"
          type="button"
          class="preset-btn"
          @click="applyPreset(p)"
        >
          <span class="preset-name">{{ p.name }}</span>
          <span class="preset-desc">{{ p.summary }}</span>
        </button>
      </div>
    </section>

    <div class="workspace">
      <aside class="panel-left">
        <section class="card">
          <h2>1. 实验与模型标注</h2>
          <div class="field-block">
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
          <div class="field-block">
            <label>实验名称</label>
            <input
              v-model="expName"
              type="text"
              :placeholder="rules.expName.example"
            />
            <small class="field-hint">{{ rules.expName.hint }}</small>
            <small v-if="rules.expName.validate(expName)" class="field-err">
              {{ rules.expName.validate(expName) }}
            </small>
          </div>
          <div class="field-block">
            <label>模型范围（仅标注，P1 固定跑完整链路）</label>
            <input :value="`${modelScope} 完整链路（等温经典公式 + 高斯峰 + TCD/FID）`" type="text" readonly />
          </div>
        </section>

        <section class="card">
          <h2>2. 色谱柱与流速（主显 mL/min 与 cm/s）</h2>

          <div class="slider-block">
            <div class="slider-head">
              <span>柱长 (m)</span>
              <input
                v-model.number="form.column.column_length_m"
                type="number"
                step="1"
                class="fine-num"
                :placeholder="rules.columnLengthM.example"
                @input="scheduleDebouncedPreview"
                @change="flushImmediatePreview"
              />
            </div>
            <input
              v-model.number="form.column.column_length_m"
              type="range"
              min="5"
              max="100"
              step="1"
              @input="notifySliderBoundary('柱长', form.column.column_length_m, 5, 100); scheduleDebouncedPreview()"
              @change="flushImmediatePreview"
            />
            <small class="field-hint">{{ rules.columnLengthM.hint }}</small>
            <small v-if="rules.columnLengthM.validate(form.column.column_length_m)" class="field-err">
              {{ rules.columnLengthM.validate(form.column.column_length_m) }}
            </small>
          </div>

          <div class="slider-block">
            <div class="slider-head">
              <span>柱内径 dc (mm)</span>
              <input
                v-model.number="innerDiameterMm"
                type="number"
                step="0.01"
                class="fine-num"
                :placeholder="rules.innerDiameterMm.example"
                @input="scheduleDebouncedPreview"
                @change="flushImmediatePreview"
              />
            </div>
            <input
              v-model.number="innerDiameterMm"
              type="range"
              min="0.10"
              max="0.53"
              step="0.01"
              @input="notifySliderBoundary('柱内径', innerDiameterMm, 0.10, 0.53); scheduleDebouncedPreview()"
              @change="flushImmediatePreview"
            />
            <small class="field-hint">{{ rules.innerDiameterMm.hint }}</small>
            <small v-if="rules.innerDiameterMm.validate(innerDiameterMm)" class="field-err">
              {{ rules.innerDiameterMm.validate(innerDiameterMm) }}
            </small>
          </div>

          <div class="slider-block">
            <div class="slider-head">
              <span>载气体积流量 (mL/min)</span>
              <input
                :value="flowMlMin.toFixed(3)"
                type="number"
                step="0.05"
                class="fine-num"
                :placeholder="rules.flowMlMin.example"
                @input="flowMlMin = Number(($event.target as HTMLInputElement).value); scheduleDebouncedPreview()"
                @change="flushImmediatePreview"
              />
            </div>
            <input
              :value="flowMlMin"
              type="range"
              min="0.1"
              max="15.0"
              step="0.05"
              @input="flowMlMin = Number(($event.target as HTMLInputElement).value); notifySliderBoundary('体积流量 (mL/min)', flowMlMin, 0.1, 15.0); scheduleDebouncedPreview()"
              @change="flushImmediatePreview"
            />
            <small class="field-hint">{{ rules.flowMlMin.hint }}</small>
            <small v-if="rules.flowMlMin.validate(flowMlMin)" class="field-err">
              {{ rules.flowMlMin.validate(flowMlMin) }}
            </small>
          </div>

          <div class="slider-block">
            <div class="slider-head">
              <span>载气线速度 (cm/s)</span>
              <input
                :value="velocityCmSec.toFixed(2)"
                type="number"
                step="1"
                class="fine-num"
                :placeholder="rules.velocityCmSec.example"
                @input="velocityCmSec = Number(($event.target as HTMLInputElement).value); scheduleDebouncedPreview()"
                @change="flushImmediatePreview"
              />
            </div>
            <input
              :value="velocityCmSec"
              type="range"
              min="5"
              max="120"
              step="1"
              @input="velocityCmSec = Number(($event.target as HTMLInputElement).value); notifySliderBoundary('线速度 (cm/s)', velocityCmSec, 5, 120); scheduleDebouncedPreview()"
              @change="flushImmediatePreview"
            />
            <small class="field-hint">{{ rules.velocityCmSec.hint }}</small>
            <small v-if="rules.velocityCmSec.validate(velocityCmSec)" class="field-err">
              {{ rules.velocityCmSec.validate(velocityCmSec) }}
            </small>
          </div>

          <div class="slider-block">
            <div class="slider-head">
              <span>等温柱温 (°C · {{ form.carrier.column_temperature_k.toFixed(2) }} K)</span>
              <input
                :value="columnTempC.toFixed(1)"
                type="number"
                step="1"
                class="fine-num"
                :placeholder="rules.tempC.example"
                @input="columnTempC = Number(($event.target as HTMLInputElement).value); scheduleDebouncedPreview()"
                @change="flushImmediatePreview"
              />
            </div>
            <input
              :value="columnTempC"
              type="range"
              min="-40"
              max="320"
              step="1"
              @input="columnTempC = Number(($event.target as HTMLInputElement).value); notifySliderBoundary('柱温 (°C)', columnTempC, -40, 320); scheduleDebouncedPreview()"
              @change="flushImmediatePreview"
            />
            <small class="field-hint">{{ rules.tempC.hint }}</small>
            <small v-if="rules.tempC.validate(columnTempC)" class="field-err">
              {{ rules.tempC.validate(columnTempC) }}
            </small>
          </div>
        </section>

        <section class="card">
          <h2>3. 检测器（TCD 浓度型 / FID 质量型）</h2>
          <div class="field-block">
            <label>检测器类型</label>
            <select v-model="form.detector.type" @change="flushImmediatePreview">
              <option value="TCD">TCD（浓度型，mol/mol）</option>
              <option value="FID">FID（质量型，kg/s）</option>
            </select>
          </div>

          <div class="slider-block">
            <div class="slider-head">
              <span>一阶滞后时间常数 tau (s)</span>
              <input
                v-model.number="form.detector.time_constant_tau_s"
                type="number"
                step="0.05"
                class="fine-num"
                :placeholder="rules.tauS.example"
                @input="scheduleDebouncedPreview"
                @change="flushImmediatePreview"
              />
            </div>
            <input
              v-model.number="form.detector.time_constant_tau_s"
              type="range"
              min="0"
              max="3"
              step="0.05"
              @input="notifySliderBoundary('时间常数 tau', form.detector.time_constant_tau_s, 0, 3); scheduleDebouncedPreview()"
              @change="flushImmediatePreview"
            />
            <small class="field-hint">{{ rules.tauS.hint }}</small>
            <small v-if="rules.tauS.validate(form.detector.time_constant_tau_s)" class="field-err">
              {{ rules.tauS.validate(form.detector.time_constant_tau_s) }}
            </small>
          </div>
        </section>

        <section class="card">
          <h2>4. 采样与随机种子</h2>
          <div class="slider-block">
            <div class="slider-head">
              <span>采样间隔 (s)</span>
              <input
                v-model.number="form.sampling.sample_interval_s"
                type="number"
                step="0.005"
                class="fine-num"
                :placeholder="rules.sampleIntervalS.example"
                @input="scheduleDebouncedPreview"
                @change="flushImmediatePreview"
              />
            </div>
            <input
              v-model.number="form.sampling.sample_interval_s"
              type="range"
              min="0.005"
              max="0.5"
              step="0.005"
              @input="notifySliderBoundary('采样间隔', form.sampling.sample_interval_s, 0.005, 0.5); scheduleDebouncedPreview()"
              @change="flushImmediatePreview"
            />
            <small class="field-hint">{{ rules.sampleIntervalS.hint }}</small>
            <small v-if="rules.sampleIntervalS.validate(form.sampling.sample_interval_s)" class="field-err">
              {{ rules.sampleIntervalS.validate(form.sampling.sample_interval_s) }}
            </small>
          </div>

          <div class="grid-2">
            <div class="field-block">
              <label>起始时间 (s)</label>
              <input
                v-model.number="form.sampling.start_time_s"
                type="number"
                step="1"
                :placeholder="rules.startTimeS.example"
                @input="scheduleDebouncedPreview"
                @change="flushImmediatePreview"
              />
              <small class="field-hint">{{ rules.startTimeS.hint }}</small>
              <small v-if="rules.startTimeS.validate(form.sampling.start_time_s)" class="field-err">
                {{ rules.startTimeS.validate(form.sampling.start_time_s) }}
              </small>
            </div>
            <div class="field-block">
              <label>结束时间 (s)</label>
              <input
                v-model.number="form.sampling.end_time_s"
                type="number"
                step="10"
                :placeholder="rules.endTimeS.example"
                @input="scheduleDebouncedPreview"
                @change="flushImmediatePreview"
              />
              <small class="field-hint">{{ rules.endTimeS.hint }}</small>
              <small
                v-if="rules.endTimeS.validate(form.sampling.end_time_s) || (Number.isFinite(form.sampling.end_time_s) && Number.isFinite(form.sampling.start_time_s) && form.sampling.end_time_s <= form.sampling.start_time_s)"
                class="field-err"
              >
                {{
                  rules.endTimeS.validate(form.sampling.end_time_s) ??
                  '结束时间必须大于起始时间：否则时间跨度为零或倒流，没有采样点可生成曲线；请填大于起始时间的秒数'
                }}
              </small>
            </div>
          </div>
        </section>

        <section class="card">
          <h2>5. 分析组分点选（物性自动预置，k' 滑杆调节）</h2>
          <div class="grid-2">
            <div class="field-block">
              <label>组分大类</label>
              <select v-model="selectedCategory">
                <option v-for="cat in categories" :key="cat" :value="cat">{{ cat }}</option>
              </select>
            </div>
            <div class="field-block">
              <label>选择组分（无预置 k'）</label>
              <select v-model="selectedCatalogId">
                <option v-for="item in filteredCatalog" :key="item.id" :value="item.id">
                  {{ item.name }} ({{ item.formula }})
                </option>
              </select>
            </div>
          </div>
          <button type="button" class="btn-secondary full-btn" @click="handleAddFromCatalog">
            + 点选加入所选组分
          </button>

          <div v-for="(comp, idx) in form.components" :key="idx" class="comp-box">
            <div class="comp-head">
              <strong>{{ comp.name }}</strong>
              <button
                type="button"
                class="btn-link"
                :disabled="form.components.length <= 1"
                @click="removeComponent(idx)"
              >
                移除
              </button>
            </div>
            <div class="comp-props">
              摩尔质量 {{ comp.molar_mass_kg_mol }} kg/mol · 热导率 {{ comp.thermal_cond_w_m_k }} W/(m·K) · ECN {{ comp.effective_carbon_number }}
            </div>

            <div class="slider-block">
              <div class="slider-head">
                <span>保留/容量因子 k'（随柱与柱温调节）</span>
                <input
                  v-model.number="comp.capacity_factor"
                  type="number"
                  step="0.05"
                  class="fine-num"
                  :placeholder="rules.kPrime.example"
                  @input="scheduleDebouncedPreview"
                  @change="flushImmediatePreview"
                />
              </div>
              <input
                v-model.number="comp.capacity_factor"
                type="range"
                min="0"
                max="15"
                step="0.05"
                @input="notifySliderBoundary(`${comp.name} 容量因子 k'`, comp.capacity_factor, 0, 15); scheduleDebouncedPreview()"
                @change="flushImmediatePreview"
              />
              <small class="field-hint">{{ rules.kPrime.hint }}</small>
              <small v-if="rules.kPrime.validate(comp.capacity_factor)" class="field-err">
                {{ rules.kPrime.validate(comp.capacity_factor) }}
              </small>
            </div>

            <div class="slider-block">
              <div class="slider-head">
                <span>进样峰面积 (mol/mol·s)</span>
                <input
                  v-model.number="comp.peak_area_mole_fraction_s"
                  type="number"
                  step="0.002"
                  class="fine-num"
                  :placeholder="rules.peakArea.example"
                  @input="scheduleDebouncedPreview"
                  @change="flushImmediatePreview"
                />
              </div>
              <input
                v-model.number="comp.peak_area_mole_fraction_s"
                type="range"
                min="0"
                max="0.2"
                step="0.002"
                @input="notifySliderBoundary(`${comp.name} 峰面积`, comp.peak_area_mole_fraction_s, 0, 0.2); scheduleDebouncedPreview()"
                @change="flushImmediatePreview"
              />
              <small class="field-hint">{{ rules.peakArea.hint }}</small>
              <small v-if="rules.peakArea.validate(comp.peak_area_mole_fraction_s)" class="field-err">
                {{ rules.peakArea.validate(comp.peak_area_mole_fraction_s) }}
              </small>
            </div>
          </div>

          <div class="fallback-box">
            <button type="button" class="btn-link" @click="customOpen = !customOpen">
              {{ customOpen ? '收起自定义组分后备入口' : '展开自定义组分后备入口（非主入口）' }}
            </button>
            <div v-if="customOpen" class="custom-fields">
              <div class="field-block">
                <label>组分名称</label>
                <input v-model="customName" type="text" placeholder="环己烷" />
                <small class="field-hint">自定义名称（示例 环己烷）：用于标识非库内组分；正确范围：非空文本</small>
                <small v-if="customName.trim().length === 0" class="field-err">
                  组分名称不能为空：非空名称才能标识出峰；请填如 环己烷
                </small>
              </div>
              <div class="grid-2">
                <div class="field-block">
                  <label>摩尔质量 (kg/mol)</label>
                  <input
                    v-model.number="customMolarMass"
                    type="number"
                    step="any"
                    :placeholder="rules.customMolarMass.example"
                  />
                  <small class="field-hint">{{ rules.customMolarMass.hint }}</small>
                  <small v-if="rules.customMolarMass.validate(customMolarMass)" class="field-err">
                    {{ rules.customMolarMass.validate(customMolarMass) }}
                  </small>
                </div>
                <div class="field-block">
                  <label>热导率 (W/(m·K))</label>
                  <input
                    v-model.number="customThermalCond"
                    type="number"
                    step="any"
                    :placeholder="rules.customThermalCond.example"
                  />
                  <small class="field-hint">{{ rules.customThermalCond.hint }}</small>
                  <small v-if="rules.customThermalCond.validate(customThermalCond)" class="field-err">
                    {{ rules.customThermalCond.validate(customThermalCond) }}
                  </small>
                </div>
              </div>
              <div class="field-block">
                <label>有效碳数 ECN</label>
                <input
                  v-model.number="customEcn"
                  type="number"
                  step="any"
                  :placeholder="rules.customEcn.example"
                />
                <small class="field-hint">{{ rules.customEcn.hint }}</small>
                <small v-if="rules.customEcn.validate(customEcn)" class="field-err">
                  {{ rules.customEcn.validate(customEcn) }}
                </small>
              </div>
              <button type="button" class="btn-secondary full-btn" @click="handleAddCustomComponent">
                添加自定义组分
              </button>
            </div>
          </div>
        </section>
      </aside>

      <main class="panel-right">
        <div class="action-bar">
          <button type="button" class="btn-secondary" :disabled="busy" @click="flushImmediatePreview">
            立即预览计算
          </button>
          <button type="button" class="btn-secondary" :disabled="busy" @click="handleSaveExperiment">
            保存实验快照
          </button>
          <button type="button" class="btn-primary" :disabled="busy" @click="handleRunPersisted">
            运行并持久化
          </button>
          <button type="button" class="btn-primary" :disabled="busy" @click="handleCompareColumns">
            对比已勾选候选柱 ({{ compareSelectedIds.length }}/{{ maxCompareCount }})
          </button>
        </div>

        <ChromatogramChart
          :primary="primaryRun"
          :secondary="secondaryRun"
          :live-preview-active="livePreviewBusy"
        />

        <ComparisonPanel :primary="primaryRun" :secondary="secondaryRun" />

        <ColumnSelectorCards
          :columns="columns"
          :selected-column-id="selectedColumnId"
          :compare-selected-ids="compareSelectedIds"
          :operating-temp-k="form.carrier.column_temperature_k"
          :carrier-gas="form.carrier.name"
          :detector-type="form.detector.type"
          @select-active="handleSelectColumnCard"
          @toggle-compare="handleToggleCompare"
        />

        <section v-if="compareSelectedIds.length > 0" class="card">
          <h2>候选柱比较压降与环境参数（1～{{ maxCompareCount }} 根 · SI 单位）</h2>
          <div class="grid-2">
            <div class="field-block">
              <label>载气黏度 (Pa·s)</label>
              <input
                v-model.number="carrierViscosityPaS"
                type="number"
                step="any"
                :placeholder="rules.viscosityPaS.example"
              />
              <small class="field-hint">{{ rules.viscosityPaS.hint }}</small>
              <small v-if="rules.viscosityPaS.validate(carrierViscosityPaS)" class="field-err">
                {{ rules.viscosityPaS.validate(carrierViscosityPaS) }}
              </small>
            </div>
            <div class="field-block">
              <label>柱出口绝对压力 (Pa)</label>
              <input
                v-model.number="outletPressurePa"
                type="number"
                step="100"
                :placeholder="rules.outletPressurePa.example"
              />
              <small class="field-hint">{{ rules.outletPressurePa.hint }}</small>
              <small v-if="rules.outletPressurePa.validate(outletPressurePa)" class="field-err">
                {{ rules.outletPressurePa.validate(outletPressurePa) }}
              </small>
            </div>
          </div>
        </section>

        <CompareCharts v-if="compareItems.length > 0" :items="compareItems" />

        <section class="card">
          <h2>运行历史（可设为 Run A / Run B 叠加对比）</h2>
          <div v-if="runHistory.length === 0" class="empty-note">尚无本次会话运行记录。</div>
          <table v-else class="history-table">
            <thead>
              <tr>
                <th>标签</th>
                <th>时间</th>
                <th>检测器</th>
                <th>持久化状态</th>
                <th>校验和 (前 12 位)</th>
                <th>对比</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(item, idx) in runHistory" :key="idx">
                <td>{{ item.label }}</td>
                <td>{{ item.timestamp }}</td>
                <td>{{ item.result.detector_type }}</td>
                <td>{{ item.persisted ? `已落库 (${item.run?.status})` : '预览快照' }}</td>
                <td><code>{{ item.result.result_checksum.slice(0, 12) }}</code></td>
                <td>
                  <button type="button" class="btn-tiny" @click="primaryRun = item">Run A</button>
                  <button type="button" class="btn-tiny" @click="secondaryRun = item">Run B</button>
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
  background: var(--gc-bg-app);
  color: var(--gc-text-primary);
}

.topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: var(--gc-space-3) var(--gc-space-5);
  background: var(--gc-bg-surface);
  border-bottom: 1px solid var(--gc-border-default);
}

.brand {
  display: flex;
  align-items: baseline;
  gap: var(--gc-space-3);
}

.brand h1 {
  margin: 0;
  font-size: var(--gc-text-xl);
  color: var(--gc-text-primary);
}

.ver {
  font-size: var(--gc-text-xs);
  color: var(--gc-text-secondary);
}

.status-group {
  display: flex;
  gap: var(--gc-space-2);
}

.status-pill {
  font-size: var(--gc-text-xs);
  padding: var(--gc-space-1) var(--gc-space-3);
  border-radius: var(--gc-radius-pill);
  font-weight: 600;
}

.pill-ok {
  background: var(--gc-status-ok-bg);
  color: var(--gc-status-ok);
  border: 1px solid var(--gc-status-ok-border);
}

.pill-warn {
  background: var(--gc-severity-warning-bg);
  color: var(--gc-severity-warning);
  border: 1px solid var(--gc-severity-warning-border);
}

.banner {
  margin: var(--gc-space-2) var(--gc-space-5) 0;
  padding: var(--gc-space-2) var(--gc-space-3);
  border-radius: var(--gc-radius-md);
  font-size: var(--gc-text-xs);
}

.banner-error {
  background: var(--gc-severity-fault-bg);
  color: var(--gc-severity-fault);
  border: 1px solid var(--gc-severity-fault-border);
}

.banner-boundary {
  background: var(--gc-severity-warning-bg);
  color: var(--gc-severity-warning);
  border: 1px solid var(--gc-severity-warning-border);
}

.banner-info {
  background: var(--gc-severity-info-bg);
  color: var(--gc-severity-info);
  border: 1px solid var(--gc-severity-info-border);
}

.preset-strip {
  display: flex;
  align-items: stretch;
  gap: var(--gc-space-3);
  padding: var(--gc-space-3) var(--gc-space-5) 0;
}

.preset-label {
  font-size: var(--gc-text-xs);
  font-weight: 700;
  color: var(--gc-text-primary);
  padding-top: var(--gc-space-2);
  white-space: nowrap;
}

.preset-buttons {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: var(--gc-space-2);
  flex: 1;
}

.preset-btn {
  text-align: left;
  background: var(--gc-bg-surface);
  border: 1px solid var(--gc-border-default);
  border-radius: var(--gc-radius-md);
  box-shadow: var(--gc-shadow-card);
  padding: var(--gc-space-2) var(--gc-space-3);
  cursor: pointer;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.preset-btn:hover {
  border-color: var(--gc-color-primary);
  background: var(--gc-color-primary-soft);
}

.preset-name {
  font-size: var(--gc-text-xs);
  font-weight: 700;
  color: var(--gc-color-primary);
}

.preset-desc {
  font-size: var(--gc-text-xs);
  color: var(--gc-text-secondary);
}

.workspace {
  display: grid;
  grid-template-columns: 440px minmax(0, 1fr);
  gap: var(--gc-space-4);
  padding: var(--gc-space-4) var(--gc-space-5) var(--gc-space-6);
}

.panel-left,
.panel-right {
  display: flex;
  flex-direction: column;
  gap: var(--gc-space-4);
  min-width: 0;
}

.card {
  background: var(--gc-bg-surface);
  border: 1px solid var(--gc-border-default);
  border-radius: var(--gc-radius-lg);
  box-shadow: var(--gc-shadow-card);
  padding: var(--gc-space-4);
}

.card h2 {
  margin: 0 0 var(--gc-space-3);
  padding-bottom: var(--gc-space-2);
  border-bottom: 1px solid var(--gc-border-subtle);
  font-size: var(--gc-text-lg);
  color: var(--gc-text-primary);
}

.slider-block {
  border-bottom: 1px solid var(--gc-border-subtle);
  padding-bottom: var(--gc-space-2);
  margin-bottom: var(--gc-space-3);
}

.slider-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: var(--gc-space-2);
  font-size: var(--gc-text-xs);
  font-weight: 600;
  margin-bottom: var(--gc-space-1);
}

.slider-block input[type='range'] {
  width: 100%;
  accent-color: var(--gc-color-primary);
  cursor: pointer;
}

.fine-num {
  width: 96px;
  padding: var(--gc-space-1) var(--gc-space-2);
  font-family: var(--gc-font-mono);
  font-variant-numeric: tabular-nums;
  font-size: var(--gc-text-xs);
  text-align: right;
}

.field-block {
  display: flex;
  flex-direction: column;
  gap: var(--gc-space-1);
  margin-bottom: var(--gc-space-3);
  font-size: var(--gc-text-xs);
}

.field-hint {
  font-size: var(--gc-text-xs);
  color: var(--gc-text-muted);
  line-height: 1.4;
}

.field-err {
  font-size: var(--gc-text-xs);
  color: var(--gc-severity-fault);
  font-weight: 600;
}

.grid-2 {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--gc-space-2);
}

input,
select {
  padding: var(--gc-space-1) var(--gc-space-2);
  border: 1px solid var(--gc-border-strong);
  border-radius: var(--gc-radius-sm);
  font-size: var(--gc-text-xs);
  color: var(--gc-text-primary);
  background: var(--gc-bg-surface);
}

input[readonly] {
  background: var(--gc-bg-subtle);
  color: var(--gc-text-secondary);
}

.comp-box {
  border: 1px solid var(--gc-border-subtle);
  border-radius: var(--gc-radius-md);
  padding: var(--gc-space-3);
  margin-top: var(--gc-space-2);
  background: var(--gc-bg-subtle);
}

.comp-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-size: var(--gc-text-xs);
  margin-bottom: var(--gc-space-1);
}

.comp-props {
  font-size: var(--gc-text-xs);
  font-variant-numeric: tabular-nums;
  color: var(--gc-text-secondary);
  margin-bottom: var(--gc-space-2);
}

.fallback-box {
  margin-top: var(--gc-space-3);
  padding-top: var(--gc-space-2);
  border-top: 1px dashed var(--gc-border-default);
}

.custom-fields {
  margin-top: var(--gc-space-2);
}

.action-bar {
  display: flex;
  gap: var(--gc-space-2);
  flex-wrap: wrap;
}

.btn-primary,
.btn-secondary,
.btn-tiny,
.btn-link,
.full-btn {
  cursor: pointer;
  border-radius: var(--gc-radius-md);
  font-size: var(--gc-text-xs);
  font-weight: 600;
}

.btn-primary {
  background: var(--gc-color-primary);
  color: var(--gc-text-inverse);
  border: 1px solid var(--gc-color-primary-hover);
  padding: var(--gc-space-2) var(--gc-space-4);
}

.btn-primary:hover {
  background: var(--gc-color-primary-hover);
}

.btn-secondary {
  background: var(--gc-bg-surface);
  color: var(--gc-text-primary);
  border: 1px solid var(--gc-border-strong);
  padding: var(--gc-space-2) var(--gc-space-3);
}

.full-btn {
  width: 100%;
}

.btn-tiny {
  background: var(--gc-bg-muted);
  color: var(--gc-text-primary);
  border: 1px solid var(--gc-border-default);
  padding: 2px var(--gc-space-2);
  margin-right: var(--gc-space-1);
}

.btn-link {
  background: transparent;
  border: none;
  color: var(--gc-color-primary);
  padding: 0;
}

.history-table {
  width: 100%;
  border-collapse: collapse;
  font-size: var(--gc-text-xs);
}

.history-table th,
.history-table td {
  border: 1px solid var(--gc-border-subtle);
  padding: var(--gc-space-2);
  text-align: left;
}

.history-table th {
  background: var(--gc-bg-subtle);
  color: var(--gc-text-primary);
}

.empty-note {
  font-size: var(--gc-text-sm);
  color: var(--gc-text-secondary);
  padding: var(--gc-space-4);
  background: var(--gc-bg-subtle);
  border: 1px dashed var(--gc-border-strong);
  border-radius: var(--gc-radius-md);
  text-align: center;
}
</style>
