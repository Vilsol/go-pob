package sim

import (
	"math"

	"github.com/Vilsol/go-pob/ttk/result"
)

// ghosts fills a window's ghost lines from a baseline fight at the window's own columns: the least pool and
// committed damage of each column, as the window reads its own.
func ghosts(w *result.Window, baseline *Trace) {
	points := baseline.Points()
	n := w.Columns
	w.GhostPoolDamage, w.GhostCommittedDamage = make([]float64, n), make([]float64, n)

	for k := range n {
		x0 := w.StartSeconds + float64(k)*w.ColumnSeconds
		x1 := x0 + w.ColumnSeconds
		w.GhostPoolDamage[k] = math.Min(poolAt(points, x1), poolAt(points, x0))
		w.GhostCommittedDamage[k] = math.Min(committedAt(points, x1), committedAt(points, x0))
	}
}

// WindowWithBaseline is Window with the ghosts of a baseline run's averaged fight over the same columns: a brushed
// window's "previous run".
func (s *Session) WindowWithBaseline(q result.TraceQuery, baseline *Session) (result.Window, error) {
	w, err := s.Window(q)
	if err != nil {
		return w, err
	}

	ghosts(&w, baseline.averaged)

	return w, nil
}

// WindowWithBaseline is Window with the ghosts of a baseline pack run's averaged fight over the same columns.
func (s *PackSession) WindowWithBaseline(q result.TraceQuery, baseline *PackSession) (result.Window, error) {
	w, err := s.Window(q)
	if err != nil {
		return w, err
	}

	ghosts(&w, baseline.averaged.Merged)

	return w, nil
}
