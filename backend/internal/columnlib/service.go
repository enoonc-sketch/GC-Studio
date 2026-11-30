package columnlib

import (
	"context"
	"fmt"
	"strings"
)

// Service provides column catalog queries and hard-constraint filtering (no scoring/ranking).
type Service struct {
	repo Repository
}

// NewService constructs a column library Service backed by repo.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// ListColumns returns all catalog columns with their stationary phase and spec metadata.
func (s *Service) ListColumns(ctx context.Context) ([]ColumnRecord, error) {
	return s.repo.ListAll(ctx)
}

// FilterColumns applies hard constraints (operating temperature, carrier gas, detector type).
// Candidates failing any constraint are placed in Rejected with explicit reasons.
// No scoring, weighting, or Pareto ranking is performed.
func (s *Service) FilterColumns(ctx context.Context, req FilterRequest) (FilterResult, error) {
	if err := req.Validate(); err != nil {
		return FilterResult{}, err
	}

	all, err := s.repo.ListAll(ctx)
	if err != nil {
		return FilterResult{}, err
	}

	carrierWanted := strings.ToUpper(strings.TrimSpace(req.CarrierGas))
	detectorWanted := strings.ToUpper(strings.TrimSpace(req.DetectorType))

	eligible := make([]ColumnRecord, 0, len(all))
	rejected := make([]RejectedColumn, 0)

	for _, col := range all {
		var reasons []RejectionReason

		// 1. Hard constraint: Operating temperature vs isothermal max/min limits (SI Kelvin).
		if req.OperatingTempK != nil {
			opT := *req.OperatingTempK
			if col.MaxTempIsothermalK == nil {
				reasons = append(reasons, RejectionReason{
					Constraint: "temperature",
					Code:       "MISSING_TEMP_SPEC",
					Message:    "column max_temp_isothermal_k is NULL (unverified); blocked conservatively",
				})
			} else if opT > *col.MaxTempIsothermalK {
				reasons = append(reasons, RejectionReason{
					Constraint: "temperature",
					Code:       "EXCEEDS_MAX_TEMP",
					Message:    fmt.Sprintf("operating_temp_k (%.2f K) exceeds max_temp_isothermal_k (%.2f K)", opT, *col.MaxTempIsothermalK),
				})
			}
			if col.MinTempK != nil && opT < *col.MinTempK {
				reasons = append(reasons, RejectionReason{
					Constraint: "temperature",
					Code:       "BELOW_MIN_TEMP",
					Message:    fmt.Sprintf("operating_temp_k (%.2f K) is below min_temp_k (%.2f K)", opT, *col.MinTempK),
				})
			}
		}

		// 2. Hard constraint: Carrier gas compatibility.
		if carrierWanted != "" {
			if len(col.SupportedCarrierGases) == 0 {
				reasons = append(reasons, RejectionReason{
					Constraint: "carrier_gas",
					Code:       "MISSING_CARRIER_SPEC",
					Message:    "column supported_carrier_gases is NULL/empty; blocked conservatively",
				})
			} else if !containsFold(col.SupportedCarrierGases, carrierWanted) {
				reasons = append(reasons, RejectionReason{
					Constraint: "carrier_gas",
					Code:       "UNSUPPORTED_CARRIER_GAS",
					Message:    fmt.Sprintf("carrier gas %q is not in supported list [%s]", req.CarrierGas, strings.Join(col.SupportedCarrierGases, ",")),
				})
			}
		}

		// 3. Hard constraint: Detector compatibility.
		if detectorWanted != "" {
			if len(col.SupportedDetectors) == 0 {
				reasons = append(reasons, RejectionReason{
					Constraint: "detector",
					Code:       "MISSING_DETECTOR_SPEC",
					Message:    "column supported_detectors is NULL/empty; blocked conservatively",
				})
			} else if !containsFold(col.SupportedDetectors, detectorWanted) {
				reasons = append(reasons, RejectionReason{
					Constraint: "detector",
					Code:       "UNSUPPORTED_DETECTOR",
					Message:    fmt.Sprintf("detector %q is not in supported list [%s]", detectorWanted, strings.Join(col.SupportedDetectors, ",")),
				})
			}
		}

		if len(reasons) == 0 {
			eligible = append(eligible, col)
		} else {
			rejected = append(rejected, RejectedColumn{
				Column:  col,
				Reasons: reasons,
			})
		}
	}

	return FilterResult{
		TotalCount:    len(all),
		EligibleCount: len(eligible),
		RejectedCount: len(rejected),
		Eligible:      eligible,
		Rejected:      rejected,
	}, nil
}

func containsFold(items []string, targetUpper string) bool {
	for _, it := range items {
		if strings.ToUpper(strings.TrimSpace(it)) == targetUpper {
			return true
		}
	}
	return false
}
