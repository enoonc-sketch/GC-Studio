package simulation

import (
	"fmt"
	"math"
)

// ConvertMoleFractionsToMassFractions converts per-component mole fraction curves x_i(t) [mol/mol]
// into per-component mass fraction curves w_i(t) [kg/kg] using each component's molar mass M_i [kg/mol]
// and the carrier gas molar mass M_carrier [kg/mol]:
//
//   x_carrier(t) = 1 - sum_j x_j(t)
//   M_mix(t)     = x_carrier(t) * M_carrier + sum_j (x_j(t) * M_j)
//   w_i(t)       = (x_i(t) * M_i) / M_mix(t)
//
// This guarantees that TCD (concentration-sensitive, mole fraction) and FID (mass-flow-sensitive,
// mass fraction) never reuse the same raw concentration array without thermodynamic conversion.
func ConvertMoleFractionsToMassFractions(
	carrierMolarMassKgMol float64,
	compMolarMassesKgMol []float64,
	moleFractions [][]float64,
) ([][]float64, error) {
	if math.IsNaN(carrierMolarMassKgMol) || math.IsInf(carrierMolarMassKgMol, 0) || carrierMolarMassKgMol <= 0 {
		return nil, fmt.Errorf("%w: carrier_molar_mass_kg_mol must be finite and > 0", ErrInvalidInput)
	}
	numComp := len(compMolarMassesKgMol)
	if numComp == 0 || len(moleFractions) != numComp {
		return nil, fmt.Errorf("%w: component molar mass count must match mole fraction curves", ErrInvalidInput)
	}
	nPts := len(moleFractions[0])
	if nPts == 0 {
		return nil, fmt.Errorf("%w: mole fraction curves must be non-empty", ErrInvalidInput)
	}

	for c := 0; c < numComp; c++ {
		m := compMolarMassesKgMol[c]
		if math.IsNaN(m) || math.IsInf(m, 0) || m <= 0 {
			return nil, fmt.Errorf("%w: component[%d] molar_mass_kg_mol must be finite and > 0", ErrInvalidInput, c)
		}
		if len(moleFractions[c]) != nPts {
			return nil, fmt.Errorf("%w: component[%d] curve length mismatch", ErrInvalidInput, c)
		}
	}

	massFractions := make([][]float64, numComp)
	for c := 0; c < numComp; c++ {
		massFractions[c] = make([]float64, nPts)
	}

	for i := 0; i < nPts; i++ {
		sumX := 0.0
		sumXM := 0.0
		for c := 0; c < numComp; c++ {
			x := moleFractions[c][i]
			if math.IsNaN(x) || math.IsInf(x, 0) || x < 0 {
				return nil, fmt.Errorf("%w: invalid mole fraction at component[%d] point %d", ErrInvalidInput, c, i)
			}
			sumX += x
			sumXM += x * compMolarMassesKgMol[c]
		}
		if sumX > 1.0+1e-9 {
			return nil, fmt.Errorf("%w: sum of mole fractions (%g) exceeds 1.0 at point %d", ErrInvalidInput, sumX, i)
		}
		xCarrier := 1.0 - sumX
		if xCarrier < 0 {
			xCarrier = 0
		}
		mMix := xCarrier*carrierMolarMassKgMol + sumXM
		if math.IsNaN(mMix) || math.IsInf(mMix, 0) || mMix <= 0 {
			return nil, fmt.Errorf("%w: non-positive mixture molar mass at point %d", ErrInvalidInput, i)
		}
		for c := 0; c < numComp; c++ {
			massFractions[c][i] = (moleFractions[c][i] * compMolarMassesKgMol[c]) / mMix
		}
	}

	return massFractions, nil
}
