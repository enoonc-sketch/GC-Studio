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
  background: #ffffff;
  border: 1px solid #d1d5db;
  border-radius: 6px;
  padding: 14px;
}

.header-row {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 12px;
  margin-bottom: 12px;
}

.header-row h2 {
  margin: 0 0 4px;
  font-size: 15px;
}

.sub-hint {
  margin: 0;
  font-size: 12px;
  color: #4b5563;
}

.summary-tag {
  font-size: 12px;
  font-weight: 600;
  padding: 4px 10px;
  border-radius: 4px;
  background: #eff6ff;
  color: #1e40af;
  border: 1px solid #bfdbfe;
  white-space: nowrap;
}

.card-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 10px;
  max-height: 360px;
  overflow-y: auto;
  padding-right: 2px;
}

.col-card {
  border: 1px solid #d1d5db;
  border-radius: 6px;
  padding: 10px;
  background: #ffffff;
  cursor: pointer;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 8px;
}

.col-card.is-selected {
  border-color: #1d4ed8;
  box-shadow: 0 0 0 2px rgba(29, 78, 216, 0.18);
  background: #f8faff;
}

.col-card.is-ineligible {
  background: #f3f4f6;
  border-color: #d1d5db;
  opacity: 0.78;
}

.col-card-top {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 8px;
}

.col-title {
  font-size: 13px;
  font-weight: 700;
  color: #111827;
}

.col-mfg {
  font-size: 11px;
  color: #4b5563;
}

.status-badge {
  font-size: 11px;
  font-weight: 600;
  padding: 2px 6px;
  border-radius: 4px;
  white-space: nowrap;
}

.badge-pass {
  background: #ecfdf5;
  color: #065f46;
  border: 1px solid #a7f3d0;
}

.badge-block {
  background: #fee2e2;
  color: #991b1b;
  border: 1px solid #fecaca;
}

.col-meta {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 3px 6px;
  font-size: 11px;
  color: #374151;
}

.reason-box {
  background: #fef2f2;
  border: 1px solid #fecaca;
  color: #991b1b;
  border-radius: 4px;
  padding: 6px 8px;
  font-size: 11px;
  line-height: 1.4;
}

.col-card-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  border-top: 1px solid #e5e7eb;
  padding-top: 6px;
  font-size: 11px;
}

.cmp-check {
  display: flex;
  align-items: center;
  gap: 4px;
  cursor: pointer;
  color: #111827;
  font-weight: 500;
}

.col-id {
  color: #6b7280;
}

.empty-box {
  font-size: 12px;
  color: #6b7280;
  padding: 12px;
  border: 1px dashed #d1d5db;
  border-radius: 4px;
}
</style>
