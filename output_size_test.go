package main

import "testing"

func TestOutputSizePolicy(t *testing.T) {
	const mb = 1 << 20
	for _, tc := range []struct {
		op               string
		source, out      int64
		invalid, discard bool
	}{
		{"scan", mb, mb, true, false}, {"convert", 0, mb, true, false}, {"convert", mb, 0, true, false}, {"convert", mb, -1, true, false},
		{"convert", mb, 110 * mb, false, false}, {"convert", mb, 110*mb + 1, false, true}, {"convert", 1 << 61, 1 << 62, false, false},
	} {
		j := arrJob{Op: tc.op, arrItem: arrItem{Size: tc.source}}
		x := arrResponse{State: "Ready", Size: tc.out}
		err := j.checkOutputSize(&x)
		if (err != nil) != tc.invalid || x.discardOutput != tc.discard || (x.State == "Skipped") != tc.discard {
			t.Errorf("%+v got %+v %v", tc, x, err)
		}
	}
}
