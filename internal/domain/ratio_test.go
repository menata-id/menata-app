package domain

import "testing"

// A ratio says "part/whole", and nothing while there is nothing to count.
func TestRatioSaysNothingWhileTheWholeIsZero(t *testing.T) {
	r := ComputeExpr{Op: ComputeRatio, Args: []ComputeExpr{{Field: "fld_done"}, {Field: "fld_all"}}}
	if v, ok := r.Eval(map[string]any{"fld_done": 3.0, "fld_all": 6.0}, nil); !ok || v != "3/6" {
		t.Errorf("got %v, %v", v, ok)
	}
	if v, ok := r.Eval(map[string]any{"fld_all": 2.0}, nil); !ok || v != "0/2" {
		t.Errorf("nothing done is 0 of them: got %v, %v", v, ok)
	}
	if v, ok := r.Eval(map[string]any{"fld_done": 0.0, "fld_all": 0.0}, nil); ok {
		t.Errorf("nothing to count said %v", v)
	}
}
