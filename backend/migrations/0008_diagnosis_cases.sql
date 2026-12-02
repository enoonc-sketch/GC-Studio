-- P8.1: Rule-based fault diagnosis seed case library.

CREATE TABLE IF NOT EXISTS diagnosis_cases (
    id                TEXT PRIMARY KEY,
    title             TEXT NOT NULL,
    fault_code        TEXT NOT NULL,
    description       TEXT NOT NULL,
    symptom_json      TEXT NOT NULL,
    expected_severity TEXT NOT NULL CHECK (expected_severity IN ('info', 'warning', 'fault')),
    created_at        TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_diagnosis_cases_fault_code
    ON diagnosis_cases (fault_code ASC);

CREATE TABLE IF NOT EXISTS diagnosis_case_checks (
    id         TEXT PRIMARY KEY,
    case_id    TEXT NOT NULL REFERENCES diagnosis_cases(id) ON DELETE CASCADE,
    check_text TEXT NOT NULL,
    sort_order INTEGER NOT NULL CHECK (sort_order >= 1)
);

CREATE INDEX IF NOT EXISTS idx_diagnosis_case_checks_case_sort
    ON diagnosis_case_checks (case_id, sort_order ASC);

-- 10 reproducible seed cases corresponding 1-to-1 with the 10 diagnosis rules.
INSERT OR IGNORE INTO diagnosis_cases (id, title, fault_code, description, symptom_json, expected_severity, created_at) VALUES
('case-baseline-drift', '基线单调漂移', 'BASELINE_DRIFT',
 '运行窗口内基线呈现单调上升或下降且漂移幅度超过 5 倍噪声 σ：检测器温度未稳、载气流量漂移、柱流失或进样口污染均会引起基线持续偏离；建议依次检查检测器温度稳定状态、载气稳流状态、柱老化情况及进样口洁净度。',
 '{"noise_sigma":1.0,"baseline_drift_abs":7.0}', 'info', '2026-12-01T00:00:00Z'),

('case-baseline-noise', '基线噪声偏高', 'BASELINE_NOISE_HIGH',
 '基线噪声 σ 超过满量程的 2%：检测器老化、气路微漏、电磁干扰或载气纯度不足会导致高频毛刺显著增大；建议检查气路密封性、确认载气纯度与过滤器状态并排查接地与干扰源。',
 '{"noise_sigma":3.0,"full_scale":100.0}', 'warning', '2026-12-01T00:00:00Z'),

('case-peak-tailing', '色谱峰严重拖尾', 'PEAK_TAILING',
 '峰在 10% 高度处不对称因子 As 大于 1.5：进样口或柱头存在活性位点、柱过载、流路死体积或柱温偏低会导致组分滞留拖尾；建议检查衬管与隔垫状态、核实进样量与分流比、检查柱头截切与接头死体积。',
 '{"peak_as":1.8}', 'warning', '2026-12-01T00:00:00Z'),

('case-peak-fronting', '色谱峰前伸', 'PEAK_FRONTING',
 '峰在 10% 高度处不对称因子 As 小于 0.7：固定相过载、溶剂聚焦效应或进样量过大易导致峰前沿展宽；建议减小进样量或增大分流比、检查初始柱温与溶剂沸点匹配情况。',
 '{"peak_as":0.55}', 'warning', '2026-12-01T00:00:00Z'),

('case-peak-split', '色谱峰分裂', 'PEAK_SPLIT',
 '相邻两峰间距小于 0.5 倍平均半峰宽且谷高高于 30% 峰高：进样动作不连贯、柱效下降或柱头受损会导致单组分峰分裂为双峰；建议检查进样针与进样速度、核查柱头安装深度与柱头污染。',
 '{"split_gap_s":1.0,"avg_wh_s":3.0,"valley_ratio":0.45}', 'fault', '2026-12-01T00:00:00Z'),

('case-retention-shift', '保留时间漂移', 'RETENTION_SHIFT',
 '实测保留时间 tR 与同条件仿真对照偏差超过 2%：柱温或载气流速漂移、进口压力变化或色谱柱老化会改变组分分配与迁移速度；建议核对柱温校准、检查进口压力/质量流量稳定性并评估色谱柱老化程度。',
 '{"measured_tr_s":105.0,"simulated_tr_s":100.0}', 'warning', '2026-12-01T00:00:00Z'),

('case-resolution-low', '关键峰对分离度不足', 'RESOLUTION_LOW',
 '相邻关键峰对分离度 Rs 小于 1.0：柱效不足、程序升温速率过快或固定相选择不当会导致峰严重重叠影响定量；建议降低升温速率、检查载气线速度是否偏离最佳值并核查色谱柱极性与长度匹配。',
 '{"resolution_rs":0.75}', 'fault', '2026-12-01T00:00:00Z'),

('case-ghost-peak', '空白对照检出鬼峰', 'GHOST_PEAK',
 '空白基线段出现高于 6 倍噪声 σ 的异常峰：进样口残留、载气污染或柱流失会在无样进样时产生假峰；建议清洗或更换进样口衬管与隔垫、执行色谱柱高温老化并检查载气捕集阱。',
 '{"blank_noise_sigma":1.0,"blank_peak_height":9.0}', 'warning', '2026-12-01T00:00:00Z'),

('case-oven-unstable', '柱箱温度控制不稳定', 'OVEN_UNSTABLE',
 '运行记录显示柱箱最大温差超过 2 K 或 RMS 温差超过 1 K：PID 参数整定不当、加热元件衰减或环境温度剧烈波动会导致柱温跟踪失稳；建议复核 PID 增益设置、检查柱箱门密封与风道循环并稳定环境温度。',
 '{"max_temp_dev_k":3.5,"rmse_temp_dev_k":1.4}', 'warning', '2026-12-01T00:00:00Z'),

('case-pressure-unstable', '进口压力控制不稳定', 'PRESSURE_UNSTABLE',
 '运行记录显示进口压力最大偏差超过 2000 Pa 或 RMS 偏差超过 1000 Pa：气路泄漏、压力控制器响应异常或上游气源供压不稳会引起载气压力波动；建议检漏进样口与柱接头、检查上游减压阀压力并复核压力控制回路。',
 '{"max_press_dev_pa":3500.0,"rmse_press_dev_pa":1500.0}', 'warning', '2026-12-01T00:00:00Z');

INSERT OR IGNORE INTO diagnosis_case_checks (id, case_id, check_text, sort_order) VALUES
('chk-drift-1', 'case-baseline-drift', '检查检测器温度是否已稳定在设定值容差范围内', 1),
('chk-drift-2', 'case-baseline-drift', '检查载气流量与出口压力是否保持恒定', 2),
('chk-drift-3', 'case-baseline-drift', '评估色谱柱是否在接近最高耐温下出现柱流失', 3),

('chk-noise-1', 'case-baseline-noise', '使用检漏液检查进样口隔垫与柱接头是否存在微漏', 1),
('chk-noise-2', 'case-baseline-noise', '检查载气纯度及脱氧/脱水过滤器是否饱和', 2),
('chk-noise-3', 'case-baseline-noise', '检查仪器接地及周边大功率设备电磁干扰', 3),

('chk-tail-1', 'case-peak-tailing', '检查进样口衬管是否污染或存在活性吸附点', 1),
('chk-tail-2', 'case-peak-tailing', '核查进样量与分流比，排除色谱柱过载', 2),
('chk-tail-3', 'case-peak-tailing', '检查毛细管柱两端切口与接头安装，消除死体积', 3),

('chk-front-1', 'case-peak-fronting', '减小进样量或提高分流比，验证峰形是否恢复对称', 1),
('chk-front-2', 'case-peak-fronting', '核查初始柱温与样品溶剂沸点，排查溶剂聚焦效应', 2),

('chk-split-1', 'case-peak-split', '检查进样针是否顺畅及进样动作是否一次到位', 1),
('chk-split-2', 'case-peak-split', '检查色谱柱柱头是否受损或积碳，必要时截去柱头小段', 2),
('chk-split-3', 'case-peak-split', '核查柱头在进样口衬管内的插入深度', 3),

('chk-shift-1', 'case-retention-shift', '核对柱箱温度实际值与设定值偏差', 1),
('chk-shift-2', 'case-retention-shift', '检查进口压力与载气线速度是否相对基线漂移', 2),
('chk-shift-3', 'case-retention-shift', '运行标样核查色谱柱固定相是否老化', 3),

('chk-res-1', 'case-resolution-low', '适当降低程序升温速率并延长低温保持时间', 1),
('chk-res-2', 'case-resolution-low', '核查载气线速度是否处于最佳柱效区间', 2),
('chk-res-3', 'case-resolution-low', '复核所选色谱柱极性、膜厚与柱长是否匹配目标峰对', 3),

('chk-ghost-1', 'case-ghost-peak', '检查并清洁进样口衬管、更换老化隔垫', 1),
('chk-ghost-2', 'case-ghost-peak', '在额定耐温范围内对色谱柱进行高温老化吹扫', 2),
('chk-ghost-3', 'case-ghost-peak', '检查载气气源及净化捕集阱是否被污染', 3),

('chk-oven-1', 'case-oven-unstable', '复核柱箱 PID 比例/积分/微分增益是否合理', 1),
('chk-oven-2', 'case-oven-unstable', '检查柱箱门密封条及循环风道是否正常', 2),
('chk-oven-3', 'case-oven-unstable', '检查实验室环境温度是否存在明显波动', 3),

('chk-press-1', 'case-pressure-unstable', '检查进样口隔垫、衬管 O 型圈及柱接头是否漏气', 1),
('chk-press-2', 'case-pressure-unstable', '检查上游气瓶减压阀输出压力是否稳定', 2),
('chk-press-3', 'case-pressure-unstable', '检查压力控制器反馈信号及滞后时间常数设置', 3);
