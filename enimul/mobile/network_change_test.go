package mobile

import (
	"errors"
	"strings"
	"testing"
)

func TestOnNetworkChangedReportsResetErrors(t *testing.T) {
	if got := onNetworkChanged(func() error { return nil }); got != "" {
		t.Fatalf("success returned %q", got)
	}
	if got := onNetworkChanged(func() error { return errors.New("reset failed") }); !strings.Contains(got, "reset failed") {
		t.Fatalf("failure returned %q", got)
	}
}
