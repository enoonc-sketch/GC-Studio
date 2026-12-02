<script setup lang="ts">
import { computed } from 'vue';
import type { ColumnRecord, DetectorType, RejectionReason } from '../types/gc';
import { kelvinToCelsius, metersToMm } from '../utils/units';

const props = defineProps<{
  columns: ColumnRecord[];
  selectedColumnId: string;
  compareSelectedIds: string[];
  operatingTempK: number;
  carrierGas: string;
  detectorType: DetectorType;
}>();

const emit = defineEmits<{
  (e: 'select-active', col: ColumnRecord): void;
  (e: 'toggle-compare', columnId: string): void;
}>();

interface EvaluatedColumn {
  col: ColumnRecord;
  eligible: boolean;
  reasons: RejectionReason[];
}

const evaluatedList = computed<EvaluatedColumn[]>(() => {
  const carrierWanted = props.carrierGas.trim().toUpperCase();
  const detWanted = props.detectorType.trim().toUpperCase();

  return props.columns.map((col) => {
    const reasons: RejectionReason[] = [];

    if (col.max_temp_isothermal_k === null || col.max_temp_isothermal_k === undefined) {
      reasons.push({
        constraint: 'temperature',
        code: 'MISSING_TEMP_SPEC',
        message: '该柱缺少公开等温最高耐温规格（NULL），为安全起见暂不建议直接选用',
      });
    } else if (props.operatingTempK > col.max_temp_isothermal_k) {
      reasons.push({
        constraint: 'temperature',
        code: 'EXCEEDS_MAX_TEMP',
        message: `当前柱温 ${kelvinToCelsius(props.operatingTempK).toFixed(1)} °C 超出该柱等温上限 ${kelvinToCelsius(col.max_temp_isothermal_k).toFixed(1)} °C，固定相易热分解流失`,
      });
    }

    if (col.min_temp_k !== null && col.min_temp_k !== undefined && props.operatingTempK < col.min_temp_k) {
      reasons.push({
        constraint: 'temperature',
        code: 'BELOW_MIN_TEMP',
        message: `当前柱温 ${kelvinToCelsius(props.operatingTempK).toFixed(1)} °C 低于该柱最低适用温度 ${kelvinToCelsius(col.min_temp_k).toFixed(1)} °C`,
      });
    }

    if (carrierWanted) {
      if (col.supported_carrier_gases.length === 0) {
        reasons.push({
          constraint: 'carrier_gas',
          code: 'MISSING_CARRIER_SPEC',
          message: '该柱缺少公开兼容载气规格（NULL/空），为安全起见暂不建议直接选用',
        });
      } else if (!col.supported_carrier_gases.some((g) => g.trim().toUpperCase() === carrierWanted)) {
        reasons.push({
          constraint: 'carrier_gas',
          code: 'UNSUPPORTED_CARRIER_GAS',
          message: `不支持载气 ${props.carrierGas}（兼容载气：${col.supported_carrier_gases.join('/')}）`,
        });
      }
    }

    if (detWanted) {
      if (col.supported_detectors.length === 0) {
        reasons.push({
          constraint: 'detector',
          code: 'MISSING_DETECTOR_SPEC',
          message: '该柱缺少公开兼容检测器规格（NULL/空），为安全起见暂不建议直接选用',
        });
      } else if (!col.supported_detectors.some((d) => d.trim().toUpperCase() === detWanted)) {
        reasons.push({
          constraint: 'detector',
          code: 'UNSUPPORTED_DETECTOR',
          message: `不支持检测器 ${props.detectorType}（兼容检测器：${col.supported_detectors.join('/')}）`,
        });
      }
    }

    return {
      col,
      eligible: reasons.length === 0,
      reasons,
    };
  });
});

function tempRangeText(col: ColumnRecord): string {
  const minTxt = col.min_temp_k != null ? `${kelvinToCelsius(col.min_temp_k).toFixed(0)} °C` : '未标注';
  const maxTxt = col.max_temp_isothermal_k != null ? `${kelvinToCelsius(col.max_temp_isothermal_k).toFixed(0)} °C` : '未标注';
  return `${minTxt} ～ ${maxTxt}`;
}
</script>

<template>
  <section class="card">
    <div class="header-row">
      <div>
        <h2>色谱柱库卡片点选（共 {{ columns.length }} 根）</h2>
        <p class="sub-hint">
          单击卡片选为当前实验柱（同步柱长与内径）；勾选“加入比较”可在下方多柱曲线叠加与 Rs 对比。不合规卡片置灰并标明原因。
        </p>
      </div>
      <span class="summary-tag">
        当前合规：{{ evaluatedList.filter((x) => x.eligible).length }} / {{ evaluatedList.length }} 根
      </span>
    </div>

    <div v-if="columns.length === 0" class="empty-box">
      尚未加载柱库数据（请确认后端已启动并完成数据库迁移）。
    </div>

    <div class="card-grid">
      <div
        v-for="item in evaluatedList"
        :key="item.col.id"
        class="col-card"
        :class="{
          'is-selected': selectedColumnId === item.col.id,
          'is-ineligible': !item.eligible,
        }"
        @click="emit('select-active', item.col)"
      >
        <div class="col-card-top">
          <div>
            <div class="col-title">{{ item.col.model_name }}</div>
            <div class="col-mfg">{{ item.col.manufacturer }} · {{ item.col.column_type }}</div>
          </div>
          <span class="status-badge" :class="item.eligible ? 'badge-pass' : 'badge-block'">
            {{ item.eligible ? '合规' : '不合规' }}
          </span>
        </div>

        <div class="col-meta">
          <span>柱长：{{ item.col.length_m != null ? `${item.col.length_m} m` : '未标注' }}</span>
          <span>内径：{{ item.col.inner_diameter_m != null ? `${metersToMm(item.col.inner_diameter_m).toFixed(2)} mm` : '未标注' }}</span>
          <span>适用柱温：{{ tempRangeText(item.col) }}</span>
          <span>载气/检测器：{{ item.col.supported_carrier_gases.join('/') || '-' }} · {{ item.col.supported_detectors.join('/') || '-' }}</span>
        </div>

        <div v-if="!item.eligible" class="reason-box">
          <div v-for="(r, idx) in item.reasons" :key="idx">• {{ r.message }}</div>
        </div>

        <div class="col-card-footer" @click.stop>
          <label class="cmp-check">
            <input
              type="checkbox"
              :checked="compareSelectedIds.includes(item.col.id)"
              @change="emit('toggle-compare', item.col.id)"
            />
            <span>加入多柱比较</span>
          </label>
          <span class="col-id">{{ item.col.id }}</span>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.card {
  background: var(--gc-bg-surface);
  border: 1px solid var(--gc-border-default);
  border-radius: var(--gc-radius-lg);
  box-shadow: var(--gc-shadow-card);
  padding: var(--gc-space-4);
}

.header-row {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: var(--gc-space-3);
  margin-bottom: var(--gc-space-3);
}

.header-row h2 {
  margin: 0 0 var(--gc-space-1);
  font-size: var(--gc-text-lg);
  color: var(--gc-text-primary);
}

.sub-hint {
  margin: 0;
  font-size: var(--gc-text-xs);
  color: var(--gc-text-secondary);
}

.summary-tag {
  font-size: var(--gc-text-xs);
  font-weight: 600;
  padding: var(--gc-space-1) var(--gc-space-3);
  border-radius: var(--gc-radius-pill);
  background: var(--gc-color-primary-soft);
  color: var(--gc-color-primary);
  border: 1px solid var(--gc-color-primary-border);
  white-space: nowrap;
}

.card-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: var(--gc-space-3);
  max-height: 360px;
  overflow-y: auto;
  padding-right: 2px;
}

.col-card {
  border: 1px solid var(--gc-border-default);
  border-radius: var(--gc-radius-md);
  padding: var(--gc-space-3);
  background: var(--gc-bg-surface);
  cursor: pointer;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: var(--gc-space-2);
}

.col-card.is-selected {
  border: 2px solid var(--gc-color-primary);
  box-shadow: var(--gc-shadow-focus);
  background: var(--gc-color-primary-soft);
}

.col-card.is-selected .col-title::before {
  content: '✓ ';
  color: var(--gc-color-primary);
}

.col-card.is-ineligible {
  background: var(--gc-bg-muted);
  border-color: var(--gc-border-default);
  opacity: 0.82;
}

.col-card-top {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: var(--gc-space-2);
}

.col-title {
  font-size: var(--gc-text-sm);
  font-weight: 700;
  color: var(--gc-text-primary);
}

.col-mfg {
  font-size: var(--gc-text-xs);
  color: var(--gc-text-secondary);
}

.status-badge {
  font-size: var(--gc-text-xs);
  font-weight: 600;
  padding: 2px var(--gc-space-2);
  border-radius: var(--gc-radius-pill);
  white-space: nowrap;
}

.badge-pass {
  background: var(--gc-status-ok-bg);
  color: var(--gc-status-ok);
  border: 1px solid var(--gc-status-ok-border);
}

.badge-block {
  background: var(--gc-severity-fault-bg);
  color: var(--gc-severity-fault);
  border: 1px solid var(--gc-severity-fault-border);
}

.col-meta {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--gc-space-1) var(--gc-space-2);
  font-size: var(--gc-text-xs);
  font-variant-numeric: tabular-nums;
  color: var(--gc-text-secondary);
}

.reason-box {
  background: var(--gc-severity-fault-bg);
  border: 1px solid var(--gc-severity-fault-border);
  color: var(--gc-severity-fault);
  border-radius: var(--gc-radius-sm);
  padding: var(--gc-space-2);
  font-size: var(--gc-text-xs);
  line-height: 1.4;
}

.col-card-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  border-top: 1px solid var(--gc-border-subtle);
  padding-top: var(--gc-space-2);
  font-size: var(--gc-text-xs);
}

.cmp-check {
  display: flex;
  align-items: center;
  gap: var(--gc-space-1);
  cursor: pointer;
  color: var(--gc-text-primary);
  font-weight: 500;
}

.col-id {
  font-family: var(--gc-font-mono);
  color: var(--gc-text-muted);
}

.empty-box {
  font-size: var(--gc-text-sm);
  color: var(--gc-text-secondary);
  padding: var(--gc-space-4);
  background: var(--gc-bg-subtle);
  border: 1px dashed var(--gc-border-strong);
  border-radius: var(--gc-radius-md);
  text-align: center;
}
</style>
