package enemy

import "slices"

// Range is an input known only between two readings. An exact input has Low == High.
type Range struct {
	Low  float64 `json:"low"`
	High float64 `json:"high"`
}

// Exact is a Range with one value.
func Exact(v float64) Range { return Range{Low: v, High: v} }

// Between is the smallest Range holding every candidate.
func Between(candidates ...float64) Range {
	if len(candidates) == 0 {
		return Range{}
	}
	return Range{Low: slices.Min(candidates), High: slices.Max(candidates)}
}

// IsExact reports whether the readings agree.
func (r Range) IsExact() bool { return r.Low == r.High }

// Map applies f to both ends and keeps them ordered, for a monotonic f.
func (r Range) Map(f func(float64) float64) Range { return Between(f(r.Low), f(r.High)) }
