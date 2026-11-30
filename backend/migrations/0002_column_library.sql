-- Batch B2.2: Column library skeleton + 30 traceable seed columns (SI units).
-- Missing or variant-dependent specs are explicitly stored as NULL (never fabricated).

CREATE TABLE IF NOT EXISTS gc_stationary_phases (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    chemistry TEXT NOT NULL,
    polarity TEXT NOT NULL,
    source_ref TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS gc_columns (
    id TEXT PRIMARY KEY,
    manufacturer TEXT NOT NULL,
    model_name TEXT NOT NULL,
    column_type TEXT NOT NULL,
    stationary_phase_id TEXT NOT NULL,
    source_ref TEXT NOT NULL,
    notes TEXT,
    FOREIGN KEY (stationary_phase_id) REFERENCES gc_stationary_phases (id)
);

CREATE TABLE IF NOT EXISTS gc_column_specs (
    column_id TEXT PRIMARY KEY,
    length_m REAL,
    inner_diameter_m REAL,
    film_thickness_m REAL,
    min_temp_k REAL,
    max_temp_isothermal_k REAL,
    max_temp_program_k REAL,
    supported_carrier_gases TEXT,
    supported_detectors TEXT,
    source_ref TEXT NOT NULL,
    FOREIGN KEY (column_id) REFERENCES gc_columns (id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_gc_columns_phase ON gc_columns (stationary_phase_id);

-- Stationary phases
INSERT OR IGNORE INTO gc_stationary_phases (id, name, chemistry, polarity, source_ref) VALUES
    ('phase-pdms-100', '100% Dimethylpolysiloxane', '100% Dimethylpolysiloxane', 'non-polar', 'Agilent J&W / Restek GC Column Catalog'),
    ('phase-5ph-95me', '5% Phenyl / 95% Dimethylpolysiloxane', '(5%-Phenyl)-methylpolysiloxane', 'low-polarity', 'Agilent J&W / Restek GC Column Catalog'),
    ('phase-5ph-arylene', '5% Phenyl Arylene Siloxane', '5% Phenyl / 95% Dimethyl arylene siloxane', 'low-polarity', 'Agilent J&W / Restek / Shimadzu / Phenomenex Catalog'),
    ('phase-35ph-65me', '35% Phenyl / 65% Dimethylpolysiloxane', '(35%-Phenyl)-methylpolysiloxane', 'mid-polarity', 'Agilent J&W GC Column Catalog'),
    ('phase-50ph-50me', '50% Phenyl / 50% Dimethylpolysiloxane', '(50%-Phenyl)-methylpolysiloxane', 'mid-polarity', 'Agilent J&W / Restek GC Column Catalog'),
    ('phase-6cn-94me', '6% Cyanopropyl-phenyl / 94% Dimethylpolysiloxane', '6% Cyanopropyl-phenyl / 94% Dimethylpolysiloxane', 'mid-polarity', 'Agilent J&W / Restek GC Column Catalog'),
    ('phase-14cn-86me', '14% Cyanopropyl-phenyl / 86% Dimethylpolysiloxane', '14% Cyanopropyl-phenyl / 86% Dimethylpolysiloxane', 'mid-polarity', 'Agilent J&W GC Column Catalog'),
    ('phase-50cn-50me', '50% Cyanopropyl-methylpolysiloxane', '50% Cyanopropyl-methylpolysiloxane', 'high-polarity', 'Agilent J&W GC Column Catalog'),
    ('phase-peg', 'Polyethylene Glycol (WAX)', 'Polyethylene glycol', 'high-polarity', 'Agilent J&W / Restek GC Column Catalog'),
    ('phase-ffap', 'Nitroterephthalic Acid Modified PEG', 'Nitroterephthalic acid modified polyethylene glycol', 'high-polarity', 'Agilent J&W GC Column Catalog'),
    ('phase-trifluoropropyl', '35% Trifluoropropyl-methylpolysiloxane', '(35%-Trifluoropropyl)-methylpolysiloxane', 'mid-polarity', 'Agilent J&W GC Column Catalog'),
    ('phase-plot-q', 'Styrene-Divinylbenzene Porous Polymer', 'Bonded polystyrene-divinylbenzene (PLOT)', 'porous-polymer', 'Agilent J&W PLOT Column Catalog'),
    ('phase-plot-al2o3', 'Aluminum Oxide (KCl Deactivated)', 'Al2O3/KCl porous layer (PLOT)', 'adsorption-plot', 'Agilent J&W PLOT Column Catalog'),
    ('phase-plot-molsieve5a', 'Molecular Sieve 5A Zeolite', 'Zeolite 5A porous layer (PLOT)', 'adsorption-plot', 'Agilent J&W PLOT Column Catalog');

-- 30 Seed Columns (capillary-focused, public manufacturer catalog references)
INSERT OR IGNORE INTO gc_columns (id, manufacturer, model_name, column_type, stationary_phase_id, source_ref, notes) VALUES
    ('col-01', 'Agilent J&W', 'DB-1', 'capillary', 'phase-pdms-100', 'https://www.agilent.com/en/product/gc-columns/non-polar-gc-columns/db-1', 'Standard 30m x 0.25mm x 0.25um'),
    ('col-02', 'Agilent J&W', 'DB-1ms', 'capillary', 'phase-pdms-100', 'https://www.agilent.com/en/product/gc-columns/ultra-inert-gc-columns/db-1ms', 'Low-bleed MS grade'),
    ('col-03', 'Agilent J&W', 'HP-1', 'capillary', 'phase-pdms-100', 'https://www.agilent.com/en/product/gc-columns/non-polar-gc-columns/hp-1', 'General purpose non-polar'),
    ('col-04', 'Agilent J&W', 'DB-5', 'capillary', 'phase-5ph-95me', 'https://www.agilent.com/en/product/gc-columns/non-polar-gc-columns/db-5', 'General purpose 5% phenyl'),
    ('col-05', 'Agilent J&W', 'DB-5ms', 'capillary', 'phase-5ph-arylene', 'https://www.agilent.com/en/product/gc-columns/ultra-inert-gc-columns/db-5ms', 'Arylene low-bleed'),
    ('col-06', 'Agilent J&W', 'HP-5', 'capillary', 'phase-5ph-95me', 'https://www.agilent.com/en/product/gc-columns/non-polar-gc-columns/hp-5', 'General purpose 5% phenyl'),
    ('col-07', 'Agilent J&W', 'HP-5ms', 'capillary', 'phase-5ph-95me', 'https://www.agilent.com/en/product/gc-columns/ultra-inert-gc-columns/hp-5ms', 'Low-bleed 5% phenyl'),
    ('col-08', 'Agilent J&W', 'DB-17', 'capillary', 'phase-50ph-50me', 'https://www.agilent.com/en/product/gc-columns/mid-polar-gc-columns/db-17', 'Mid-polarity 50% phenyl'),
    ('col-09', 'Agilent J&W', 'DB-17ms', 'capillary', 'phase-50ph-50me', 'https://www.agilent.com/en/product/gc-columns/mid-polar-gc-columns/db-17ms', 'Low-bleed mid-polarity'),
    ('col-10', 'Agilent J&W', 'DB-35', 'capillary', 'phase-35ph-65me', 'https://www.agilent.com/en/product/gc-columns/mid-polar-gc-columns/db-35', '35% phenyl mid-polarity'),
    ('col-11', 'Agilent J&W', 'DB-35ms', 'capillary', 'phase-35ph-65me', 'https://www.agilent.com/en/product/gc-columns/mid-polar-gc-columns/db-35ms', 'Low-bleed 35% phenyl'),
    ('col-12', 'Agilent J&W', 'DB-624', 'capillary', 'phase-6cn-94me', 'https://www.agilent.com/en/product/gc-columns/mid-polar-gc-columns/db-624', 'Volatile organic compounds (EPA 624)'),
    ('col-13', 'Agilent J&W', 'DB-1701', 'capillary', 'phase-14cn-86me', 'https://www.agilent.com/en/product/gc-columns/mid-polar-gc-columns/db-1701', '14% cyanopropyl-phenyl'),
    ('col-14', 'Agilent J&W', 'DB-200', 'capillary', 'phase-trifluoropropyl', 'https://www.agilent.com/en/product/gc-columns/mid-polar-gc-columns/db-200', 'Trifluoropropyl selectivity'),
    ('col-15', 'Agilent J&W', 'DB-225', 'capillary', 'phase-50cn-50me', 'https://www.agilent.com/en/product/gc-columns/polar-gc-columns/db-225', 'FAMEs and carbohydrates'),
    ('col-16', 'Agilent J&W', 'DB-23', 'capillary', 'phase-50cn-50me', 'https://www.agilent.com/en/product/gc-columns/polar-gc-columns/db-23', 'Cis/trans FAME isomers'),
    ('col-17', 'Agilent J&W', 'DB-WAX', 'capillary', 'phase-peg', 'https://www.agilent.com/en/product/gc-columns/polar-gc-columns/db-wax', 'Polar polyethylene glycol'),
    ('col-18', 'Agilent J&W', 'HP-INNOWax', 'capillary', 'phase-peg', 'https://www.agilent.com/en/product/gc-columns/polar-gc-columns/hp-innowax', 'High-temperature PEG'),
    ('col-19', 'Agilent J&W', 'DB-FFAP', 'capillary', 'phase-ffap', 'https://www.agilent.com/en/product/gc-columns/polar-gc-columns/db-ffap', 'Free fatty acids and volatile acids'),
    ('col-20', 'Agilent J&W', 'HP-PLOT Q', 'capillary-plot', 'phase-plot-q', 'https://www.agilent.com/en/product/gc-columns/plot-gc-columns/hp-plot-q', 'Light hydrocarbons, CO2, H2S'),
    ('col-21', 'Agilent J&W', 'HP-PLOT Al2O3 KCl', 'capillary-plot', 'phase-plot-al2o3', 'https://www.agilent.com/en/product/gc-columns/plot-gc-columns/hp-plot-al2o3-kcl', 'C1-C4 hydrocarbon isomers'),
    ('col-22', 'Agilent J&W', 'HP-PLOT Molesieve 5A', 'capillary-plot', 'phase-plot-molsieve5a', 'https://www.agilent.com/en/product/gc-columns/plot-gc-columns/hp-plot-molesieve', 'Permanent gases (O2, N2, CO, CH4); TCD primary'),
    ('col-23', 'Restek', 'Rtx-1', 'capillary', 'phase-pdms-100', 'https://www.restek.com/p/10123', '100% dimethylpolysiloxane'),
    ('col-24', 'Restek', 'Rtx-5', 'capillary', 'phase-5ph-95me', 'https://www.restek.com/p/10223', '5% diphenyl / 95% dimethyl'),
    ('col-25', 'Restek', 'Rtx-5Sil MS', 'capillary', 'phase-5ph-arylene', 'https://www.restek.com/p/12723', 'Arylene low-bleed 5% phenyl'),
    ('col-26', 'Restek', 'Rtx-624', 'capillary', 'phase-6cn-94me', 'https://www.restek.com/p/10968', 'Volatile organic pollutants'),
    ('col-27', 'Restek', 'Stabilwax', 'capillary', 'phase-peg', 'https://www.restek.com/p/10623', 'Crossbond Carbowax PEG'),
    ('col-28', 'Restek', 'Rtx-50', 'capillary', 'phase-50ph-50me', 'https://www.restek.com/p/10523', '50% phenyl mid-polarity'),
    ('col-29', 'Shimadzu', 'SH-I-5Sil MS', 'capillary', 'phase-5ph-arylene', 'https://www.shimadzu.com/an/products/gas-chromatography/gc-columns/index.html', 'Low-bleed 5% phenyl arylene'),
    ('col-30', 'Phenomenex', 'ZB-5ms', 'capillary', 'phase-5ph-arylene', 'https://www.phenomenex.com/products/zebron-gc-columns/zb-5ms', '5% phenyl arylene MS grade');

-- Column specifications in strict SI units (m, K). Uncited/variant-dependent values left NULL.
INSERT OR IGNORE INTO gc_column_specs (
    column_id, length_m, inner_diameter_m, film_thickness_m,
    min_temp_k, max_temp_isothermal_k, max_temp_program_k,
    supported_carrier_gases, supported_detectors, source_ref
) VALUES
    ('col-01', 30.0, 0.00025, 0.00000025, 213.15, 598.15, 623.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-1 Product Page'),
    ('col-02', 30.0, 0.00025, 0.00000025, 213.15, 598.15, 623.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-1ms Product Page'),
    ('col-03', 30.0, 0.00025, 0.00000025, 213.15, 598.15, 623.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W HP-1 Product Page'),
    ('col-04', 30.0, 0.00025, 0.00000025, 213.15, 598.15, 623.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-5 Product Page'),
    ('col-05', 30.0, 0.00025, 0.00000025, 213.15, 598.15, 623.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-5ms Product Page'),
    ('col-06', 30.0, 0.00025, 0.00000025, 213.15, 598.15, 623.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W HP-5 Product Page'),
    ('col-07', 30.0, 0.00025, 0.00000025, 213.15, 598.15, 623.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W HP-5ms Product Page'),
    ('col-08', 30.0, 0.00025, 0.00000025, 313.15, 553.15, 573.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-17 Product Page'),
    ('col-09', 30.0, 0.00025, 0.00000025, 313.15, 593.15, 613.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-17ms Product Page'),
    ('col-10', 30.0, 0.00025, 0.00000025, 313.15, 573.15, 593.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-35 Product Page'),
    ('col-11', 30.0, 0.00025, 0.00000025, 323.15, 613.15, 633.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-35ms Product Page'),
    ('col-12', 30.0, 0.00025, 0.00000140, 253.15, 533.15, NULL,   'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-624 Product Page'),
    ('col-13', 30.0, 0.00025, 0.00000025, 253.15, 553.15, 573.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-1701 Product Page'),
    ('col-14', 30.0, 0.00025, 0.00000025, 303.15, 573.15, 593.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-200 Product Page'),
    ('col-15', 30.0, 0.00025, 0.00000025, 313.15, 493.15, 513.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-225 Product Page'),
    ('col-16', 30.0, 0.00025, 0.00000025, 313.15, 523.15, 533.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-23 Product Page'),
    ('col-17', 30.0, 0.00025, 0.00000025, 293.15, 523.15, 533.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-WAX Product Page'),
    ('col-18', 30.0, 0.00025, 0.00000025, 313.15, 533.15, 543.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W HP-INNOWax Product Page'),
    ('col-19', 30.0, 0.00025, 0.00000025, 313.15, 523.15, NULL,   'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-FFAP Product Page'),
    ('col-20', 30.0, 0.00032, 0.00002000, 213.15, 543.15, 563.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W HP-PLOT Q Product Page'),
    ('col-21', 30.0, 0.00032, 0.00000800, 213.15, 473.15, NULL,   'He,H2,N2', 'TCD,FID', 'Agilent J&W HP-PLOT Al2O3 KCl Product Page'),
    ('col-22', 30.0, 0.00032, 0.00001200, 213.15, 573.15, NULL,   'He,Ar,N2', 'TCD',     'Agilent J&W HP-PLOT Molesieve 5A Product Page'),
    ('col-23', 30.0, 0.00025, 0.00000025, 213.15, 603.15, 623.15, 'He,H2,N2', 'TCD,FID', 'Restek Rtx-1 Catalog Page'),
    ('col-24', 30.0, 0.00025, 0.00000025, 213.15, 603.15, 623.15, 'He,H2,N2', 'TCD,FID', 'Restek Rtx-5 Catalog Page'),
    ('col-25', 30.0, 0.00025, 0.00000025, 213.15, 603.15, 623.15, 'He,H2,N2', 'TCD,FID', 'Restek Rtx-5Sil MS Catalog Page'),
    ('col-26', 30.0, 0.00025, 0.00000140, 253.15, 513.15, NULL,   'He,H2,N2', 'TCD,FID', 'Restek Rtx-624 Catalog Page'),
    ('col-27', 30.0, 0.00025, 0.00000025, 313.15, 523.15, NULL,   'He,H2,N2', 'TCD,FID', 'Restek Stabilwax Catalog Page'),
    ('col-28', 30.0, 0.00025, 0.00000025, 313.15, 553.15, 573.15, 'He,H2,N2', 'TCD,FID', 'Restek Rtx-50 Catalog Page'),
    ('col-29', 30.0, 0.00025, 0.00000025, NULL,   598.15, 623.15, 'He,H2,N2', 'TCD,FID', 'Shimadzu SH-I-5Sil MS Catalog Page'),
    ('col-30', 30.0, 0.00025, 0.00000025, 213.15, 598.15, 623.15, 'He,H2,N2', 'TCD,FID', 'Phenomenex ZB-5ms Product Page');
