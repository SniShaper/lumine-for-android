package core

import (
	"encoding/json"
	"testing"
)

func TestBlockUDP443Overrides(t *testing.T) {
	old := globalBlockUDP443.Load()
	defer globalBlockUDP443.Store(old)
	globalBlockUDP443.Store(true)
	for _, tc := range []struct {
		raw  string
		want bool
	}{{"{}", true}, {`{"block_udp_443":false}`, false}, {`{"block_udp_443":true}`, true}} {
		var p Policy
		if err := json.Unmarshal([]byte(tc.raw), &p); err != nil {
			t.Fatal(err)
		}
		if got := ShouldBlockUDP443(*mergePolicies(&p, &Policy{})); got != tc.want {
			t.Errorf("%s: %v", tc.raw, got)
		}
	}
}
