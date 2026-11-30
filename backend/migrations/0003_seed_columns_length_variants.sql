-- Batch P4.2 rework: add 15 m DB-5 (col-31) and 60 m DB-5ms (col-32) capillary seed columns
-- so preset scenarios match exact physical column lengths in the catalog.

INSERT OR IGNORE INTO gc_columns (id, manufacturer, model_name, column_type, stationary_phase_id, source_ref, notes) VALUES
    ('col-31', 'Agilent J&W', 'DB-5 (15m)', 'capillary', 'phase-5ph-95me', 'https://www.agilent.com/en/product/gc-columns/non-polar-gc-columns/db-5', '15m fast-screening variant of DB-5'),
    ('col-32', 'Agilent J&W', 'DB-5ms (60m)', 'capillary', 'phase-5ph-arylene', 'https://www.agilent.com/en/product/gc-columns/ultra-inert-gc-columns/db-5ms', '60m high-resolution variant of DB-5ms');

INSERT OR IGNORE INTO gc_column_specs (
    column_id, length_m, inner_diameter_m, film_thickness_m,
    min_temp_k, max_temp_isothermal_k, max_temp_program_k,
    supported_carrier_gases, supported_detectors, source_ref
) VALUES
    ('col-31', 15.0, 0.00025, 0.00000025, 213.15, 598.15, 623.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-5 Product Page'),
    ('col-32', 60.0, 0.00025, 0.00000025, 213.15, 598.15, 623.15, 'He,H2,N2', 'TCD,FID', 'Agilent J&W DB-5ms Product Page');
