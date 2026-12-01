export type CompoundCategory =
  | '正构烷烃 (C1-C18)'
  | '烯烃与炔烃'
  | '芳香烃'
  | '醇类 (羟基)'
  | '永久气体';

// Pre-populated physical properties from standard chemical & GC reference tables (SI units).
// Retention factor k' is intentionally NOT pre-populated because k' depends on column phase and temperature.
export interface CatalogCompound {
  id: string;
  name: string;
  formula: string;
  category: CompoundCategory;
  carbon_number: number;
  molar_mass_kg_mol: number;
  thermal_cond_w_m_k: number; // ~300-373 K reference thermal conductivity [W/(m*K)]
  effective_carbon_number: number; // n-alkanes: ECN = carbon count; oxygenated/other groups per standard ECN tables
  source_note: string;
}

export const COMPOUND_CATALOG: CatalogCompound[] = [
  // C1 - C18 n-Alkanes (ECN = carbon number)
  { id: 'c1-methane', name: '甲烷 (Methane)', formula: 'CH4', category: '正构烷烃 (C1-C18)', carbon_number: 1, molar_mass_kg_mol: 0.01604, thermal_cond_w_m_k: 0.034, effective_carbon_number: 1.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=1' },
  { id: 'c2-ethane', name: '乙烷 (Ethane)', formula: 'C2H6', category: '正构烷烃 (C1-C18)', carbon_number: 2, molar_mass_kg_mol: 0.03007, thermal_cond_w_m_k: 0.021, effective_carbon_number: 2.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=2' },
  { id: 'c3-propane', name: '丙烷 (Propane)', formula: 'C3H8', category: '正构烷烃 (C1-C18)', carbon_number: 3, molar_mass_kg_mol: 0.04410, thermal_cond_w_m_k: 0.018, effective_carbon_number: 3.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=3' },
  { id: 'c4-n-butane', name: '正丁烷 (n-Butane)', formula: 'C4H10', category: '正构烷烃 (C1-C18)', carbon_number: 4, molar_mass_kg_mol: 0.05812, thermal_cond_w_m_k: 0.016, effective_carbon_number: 4.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=4' },
  { id: 'c5-n-pentane', name: '正戊烷 (n-Pentane)', formula: 'C5H12', category: '正构烷烃 (C1-C18)', carbon_number: 5, molar_mass_kg_mol: 0.07215, thermal_cond_w_m_k: 0.015, effective_carbon_number: 5.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=5' },
  { id: 'c6-n-hexane', name: '正己烷 (n-Hexane)', formula: 'C6H14', category: '正构烷烃 (C1-C18)', carbon_number: 6, molar_mass_kg_mol: 0.08618, thermal_cond_w_m_k: 0.014, effective_carbon_number: 6.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=6' },
  { id: 'c7-n-heptane', name: '正庚烷 (n-Heptane)', formula: 'C7H16', category: '正构烷烃 (C1-C18)', carbon_number: 7, molar_mass_kg_mol: 0.10020, thermal_cond_w_m_k: 0.013, effective_carbon_number: 7.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=7' },
  { id: 'c8-n-octane', name: '正辛烷 (n-Octane)', formula: 'C8H18', category: '正构烷烃 (C1-C18)', carbon_number: 8, molar_mass_kg_mol: 0.11423, thermal_cond_w_m_k: 0.013, effective_carbon_number: 8.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=8' },
  { id: 'c9-n-nonane', name: '正壬烷 (n-Nonane)', formula: 'C9H20', category: '正构烷烃 (C1-C18)', carbon_number: 9, molar_mass_kg_mol: 0.12826, thermal_cond_w_m_k: 0.012, effective_carbon_number: 9.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=9' },
  { id: 'c10-n-decane', name: '正癸烷 (n-Decane)', formula: 'C10H22', category: '正构烷烃 (C1-C18)', carbon_number: 10, molar_mass_kg_mol: 0.14228, thermal_cond_w_m_k: 0.012, effective_carbon_number: 10.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=10' },
  { id: 'c11-n-undecane', name: '正十一烷 (n-Undecane)', formula: 'C11H24', category: '正构烷烃 (C1-C18)', carbon_number: 11, molar_mass_kg_mol: 0.15631, thermal_cond_w_m_k: 0.012, effective_carbon_number: 11.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=11' },
  { id: 'c12-n-dodecane', name: '正十二烷 (n-Dodecane)', formula: 'C12H26', category: '正构烷烃 (C1-C18)', carbon_number: 12, molar_mass_kg_mol: 0.17033, thermal_cond_w_m_k: 0.011, effective_carbon_number: 12.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=12' },
  { id: 'c13-n-tridecane', name: '正十三烷 (n-Tridecane)', formula: 'C13H28', category: '正构烷烃 (C1-C18)', carbon_number: 13, molar_mass_kg_mol: 0.18436, thermal_cond_w_m_k: 0.011, effective_carbon_number: 13.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=13' },
  { id: 'c14-n-tetradecane', name: '正十四烷 (n-Tetradecane)', formula: 'C14H30', category: '正构烷烃 (C1-C18)', carbon_number: 14, molar_mass_kg_mol: 0.19839, thermal_cond_w_m_k: 0.011, effective_carbon_number: 14.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=14' },
  { id: 'c15-n-pentadecane', name: '正十五烷 (n-Pentadecane)', formula: 'C15H32', category: '正构烷烃 (C1-C18)', carbon_number: 15, molar_mass_kg_mol: 0.21241, thermal_cond_w_m_k: 0.011, effective_carbon_number: 15.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=15' },
  { id: 'c16-n-hexadecane', name: '正十六烷 (n-Hexadecane)', formula: 'C16H34', category: '正构烷烃 (C1-C18)', carbon_number: 16, molar_mass_kg_mol: 0.22644, thermal_cond_w_m_k: 0.010, effective_carbon_number: 16.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=16' },
  { id: 'c17-n-heptadecane', name: '正十七烷 (n-Heptadecane)', formula: 'C17H36', category: '正构烷烃 (C1-C18)', carbon_number: 17, molar_mass_kg_mol: 0.24047, thermal_cond_w_m_k: 0.010, effective_carbon_number: 17.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=17' },
  { id: 'c18-n-octadecane', name: '正十八烷 (n-Octadecane)', formula: 'C18H38', category: '正构烷烃 (C1-C18)', carbon_number: 18, molar_mass_kg_mol: 0.25449, thermal_cond_w_m_k: 0.010, effective_carbon_number: 18.0, source_note: 'NIST / CRC 公开物性表；正构烷烃 ECN=18' },

  // Alkenes & Alkynes
  { id: 'alkene-ethylene', name: '乙烯 (Ethylene)', formula: 'C2H4', category: '烯烃与炔烃', carbon_number: 2, molar_mass_kg_mol: 0.02805, thermal_cond_w_m_k: 0.020, effective_carbon_number: 2.0, source_note: 'NIST / CRC 公开物性表；烯烃 ECN 近似碳数' },
  { id: 'alkene-propylene', name: '丙烯 (Propylene)', formula: 'C3H6', category: '烯烃与炔烃', carbon_number: 3, molar_mass_kg_mol: 0.04208, thermal_cond_w_m_k: 0.017, effective_carbon_number: 3.0, source_note: 'NIST / CRC 公开物性表；烯烃 ECN 近似碳数' },
  { id: 'alkene-1-butene', name: '1-丁烯 (1-Butene)', formula: 'C4H8', category: '烯烃与炔烃', carbon_number: 4, molar_mass_kg_mol: 0.05611, thermal_cond_w_m_k: 0.015, effective_carbon_number: 4.0, source_note: 'NIST / CRC 公开物性表；烯烃 ECN 近似碳数' },
  { id: 'alkyne-acetylene', name: '乙炔 (Acetylene)', formula: 'C2H2', category: '烯烃与炔烃', carbon_number: 2, molar_mass_kg_mol: 0.02604, thermal_cond_w_m_k: 0.021, effective_carbon_number: 2.0, source_note: 'NIST / CRC 公开物性表；炔烃 ECN 近似碳数' },
  { id: 'alkyne-propyne', name: '丙炔 (Propyne)', formula: 'C3H4', category: '烯烃与炔烃', carbon_number: 3, molar_mass_kg_mol: 0.04006, thermal_cond_w_m_k: 0.017, effective_carbon_number: 3.0, source_note: 'NIST / CRC 公开物性表；炔烃 ECN 近似碳数' },

  // Aromatics
  { id: 'aro-benzene', name: '苯 (Benzene)', formula: 'C6H6', category: '芳香烃', carbon_number: 6, molar_mass_kg_mol: 0.07811, thermal_cond_w_m_k: 0.011, effective_carbon_number: 6.0, source_note: 'NIST / CRC 公开物性表；芳香烃 ECN 近似芳环碳数' },
  { id: 'aro-toluene', name: '甲苯 (Toluene)', formula: 'C7H8', category: '芳香烃', carbon_number: 7, molar_mass_kg_mol: 0.09214, thermal_cond_w_m_k: 0.011, effective_carbon_number: 7.0, source_note: 'NIST / CRC 公开物性表；芳香烃 ECN' },
  { id: 'aro-ethylbenzene', name: '乙苯 (Ethylbenzene)', formula: 'C8H10', category: '芳香烃', carbon_number: 8, molar_mass_kg_mol: 0.10617, thermal_cond_w_m_k: 0.010, effective_carbon_number: 8.0, source_note: 'NIST / CRC 公开物性表；芳香烃 ECN' },
  { id: 'aro-o-xylene', name: '邻二甲苯 (o-Xylene)', formula: 'C8H10', category: '芳香烃', carbon_number: 8, molar_mass_kg_mol: 0.10617, thermal_cond_w_m_k: 0.010, effective_carbon_number: 8.0, source_note: 'NIST / CRC 公开物性表；芳香烃 ECN' },

  // Alcohols (hydroxyl group)
  { id: 'alc-methanol', name: '甲醇 (Methanol)', formula: 'CH3OH', category: '醇类 (羟基)', carbon_number: 1, molar_mass_kg_mol: 0.03204, thermal_cond_w_m_k: 0.016, effective_carbon_number: 0.5, source_note: 'NIST / GC 醇类 ECN 经验表（羟基折减）' },
  { id: 'alc-ethanol', name: '乙醇 (Ethanol)', formula: 'C2H5OH', category: '醇类 (羟基)', carbon_number: 2, molar_mass_kg_mol: 0.04607, thermal_cond_w_m_k: 0.015, effective_carbon_number: 1.5, source_note: 'NIST / GC 醇类 ECN 经验表（羟基折减）' },
  { id: 'alc-1-propanol', name: '正丙醇 (1-Propanol)', formula: 'C3H7OH', category: '醇类 (羟基)', carbon_number: 3, molar_mass_kg_mol: 0.06010, thermal_cond_w_m_k: 0.014, effective_carbon_number: 2.5, source_note: 'NIST / GC 醇类 ECN 经验表（羟基折减）' },
  { id: 'alc-2-propanol', name: '异丙醇 (2-Propanol)', formula: 'C3H7OH', category: '醇类 (羟基)', carbon_number: 3, molar_mass_kg_mol: 0.06010, thermal_cond_w_m_k: 0.014, effective_carbon_number: 2.5, source_note: 'NIST / GC 醇类 ECN 经验表（羟基折减）' },
  { id: 'alc-1-butanol', name: '正丁醇 (1-Butanol)', formula: 'C4H9OH', category: '醇类 (羟基)', carbon_number: 4, molar_mass_kg_mol: 0.07412, thermal_cond_w_m_k: 0.014, effective_carbon_number: 3.5, source_note: 'NIST / GC 醇类 ECN 经验表（羟基折减）' },

  // Permanent Gases (TCD primary; non-hydrocarbon gases have negligible/zero FID carbon response)
  { id: 'gas-co2', name: '二氧化碳 (CO2)', formula: 'CO2', category: '永久气体', carbon_number: 1, molar_mass_kg_mol: 0.04401, thermal_cond_w_m_k: 0.017, effective_carbon_number: 0.01, source_note: 'NIST 气相物性表；CO2 含碳但通常在 FID 响应极弱' },
  { id: 'gas-o2', name: '氧气 (O2)', formula: 'O2', category: '永久气体', carbon_number: 0, molar_mass_kg_mol: 0.03200, thermal_cond_w_m_k: 0.026, effective_carbon_number: 0.01, source_note: 'NIST 气相物性表；永久气体适用于 TCD' },
  { id: 'gas-n2', name: '氮气 (N2)', formula: 'N2', category: '永久气体', carbon_number: 0, molar_mass_kg_mol: 0.02801, thermal_cond_w_m_k: 0.026, effective_carbon_number: 0.01, source_note: 'NIST 气相物性表；永久气体适用于 TCD' },
  { id: 'gas-co', name: '一氧化碳 (CO)', formula: 'CO', category: '永久气体', carbon_number: 1, molar_mass_kg_mol: 0.02801, thermal_cond_w_m_k: 0.025, effective_carbon_number: 0.01, source_note: 'NIST 气相物性表；CO 含碳但通常在 FID 响应极弱' },
  { id: 'gas-h2s', name: '硫化氢 (H2S)', formula: 'H2S', category: '永久气体', carbon_number: 0, molar_mass_kg_mol: 0.03408, thermal_cond_w_m_k: 0.015, effective_carbon_number: 0.01, source_note: 'NIST 气相物性表；永久气体/酸性气体' },
  { id: 'gas-h2', name: '氢气 (H2)', formula: 'H2', category: '永久气体', carbon_number: 0, molar_mass_kg_mol: 0.00202, thermal_cond_w_m_k: 0.182, effective_carbon_number: 0.01, source_note: 'NIST 气相物性表；高热导率载气/组分' },
  { id: 'gas-ar', name: '氩气 (Ar)', formula: 'Ar', category: '永久气体', carbon_number: 0, molar_mass_kg_mol: 0.03995, thermal_cond_w_m_k: 0.018, effective_carbon_number: 0.01, source_note: 'NIST 气相物性表；惰性载气/永久气体' },
];
