// Chromatographic display units <-> SI internal units (D6).
// Area of circular column: A = pi * (dc / 2)^2 [m^2].
// Volumetric flow rate: F [m^3/s] = u [m/s] * A [m^2]; 1 mL/min = 1e-6 / 60 [m^3/s].

export const ABSOLUTE_ZERO_CELSIUS = -273.15;

export function metersToMm(m: number): number {
  return m * 1000;
}

export function mmToMeters(mm: number): number {
  return mm / 1000;
}

export function metersToUm(m: number): number {
  return m * 1e6;
}

export function umToMeters(um: number): number {
  return um / 1e6;
}

export function mpsToCmPerSec(uMps: number): number {
  return uMps * 100;
}

export function cmPerSecToMps(uCmps: number): number {
  return uCmps / 100;
}

export function kelvinToCelsius(k: number): number {
  return k - 273.15;
}

export function celsiusToKelvin(c: number): number {
  return c + 273.15;
}

export function crossSectionAreaM2(innerDiameterM: number): number {
  const r = innerDiameterM / 2;
  return Math.PI * r * r;
}

export function velocityMpsToMlPerMin(uMps: number, innerDiameterM: number): number {
  const areaM2 = crossSectionAreaM2(innerDiameterM);
  const flowM3PerS = uMps * areaM2;
  return (flowM3PerS * 60) / 1e-6;
}

export function mlPerMinToVelocityMps(flowMlPerMin: number, innerDiameterM: number): number {
  const areaM2 = crossSectionAreaM2(innerDiameterM);
  if (areaM2 <= 0) return 0;
  const flowM3PerS = (flowMlPerMin * 1e-6) / 60;
  return flowM3PerS / areaM2;
}

export interface FieldRule {
  example: string;
  hint: string;
  validate: (rawValue: number) => string | null;
}

export function checkPositiveField(
  fieldLabel: string,
  unitLabel: string,
  example: string,
  why: string,
  rangeText: string,
): FieldRule {
  return {
    example,
    hint: `${unitLabel}（示例 ${example}）：${why}；正确范围：${rangeText}`,
    validate: (v: number) => {
      if (!Number.isFinite(v)) {
        return `${fieldLabel} 格式错误：输入不是有效数字（NaN/Inf 无法计算）；请填如 ${example}（${rangeText}）`;
      }
      if (v <= 0) {
        return `${fieldLabel} 不能小于或等于 0：${why}；请填如 ${example}（${rangeText}）`;
      }
      return null;
    },
  };
}

export function checkCelsiusField(
  fieldLabel: string,
  example: string,
  why: string,
  rangeText: string,
): FieldRule {
  return {
    example,
    hint: `°C（内部转 K，示例 ${example}）：${why}；正确范围：${rangeText}`,
    validate: (c: number) => {
      if (!Number.isFinite(c)) {
        return `${fieldLabel} 格式错误：输入不是有效数字（NaN/Inf 无法计算）；请填如 ${example}（${rangeText}）`;
      }
      if (c <= ABSOLUTE_ZERO_CELSIUS) {
        return `${fieldLabel} 不能低于或等于绝对零度（-273.15 °C）：${why}；请填如 ${example}（${rangeText}）`;
      }
      return null;
    },
  };
}

export function checkNonNegField(
  fieldLabel: string,
  unitLabel: string,
  example: string,
  why: string,
  rangeText: string,
): FieldRule {
  return {
    example,
    hint: `${unitLabel}（示例 ${example}）：${why}；正确范围：${rangeText}`,
    validate: (v: number) => {
      if (!Number.isFinite(v)) {
        return `${fieldLabel} 格式错误：输入不是有效数字（NaN/Inf 无法计算）；请填如 ${example}（${rangeText}）`;
      }
      if (v < 0) {
        return `${fieldLabel} 不能为负数：${why}；请填如 ${example}（${rangeText}）`;
      }
      return null;
    },
  };
}

export function checkAnyFiniteField(
  fieldLabel: string,
  unitLabel: string,
  example: string,
  why: string,
  rangeText: string,
): FieldRule {
  return {
    example,
    hint: `${unitLabel}（示例 ${example}）：${why}；正确范围：${rangeText}`,
    validate: (v: number) => {
      if (!Number.isFinite(v)) {
        return `${fieldLabel} 格式错误：输入不是有效数字；请填如 ${example}（${rangeText}）`;
      }
      return null;
    },
  };
}
