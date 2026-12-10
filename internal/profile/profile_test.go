package profile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLookup(t *testing.T) {
	tests := []struct {
		input      string
		wantName   string
		wantWMIArg int
		wantODVP0  int
		wantOK     bool
	}{
		{input: "performance", wantName: NamePerformance, wantWMIArg: 0x19000002, wantODVP0: 1, wantOK: true},
		{input: "PERFORMANCE", wantName: NamePerformance, wantWMIArg: 0x19000002, wantODVP0: 1, wantOK: true},
		{input: "entertainment", wantName: NameEntertainment, wantWMIArg: 0x19000003, wantODVP0: 0, wantOK: true},
		{input: "powersaving", wantName: NamePowerSaving, wantWMIArg: 0x19000001, wantODVP0: 2, wantOK: true},
		{input: "power-saving", wantName: NamePowerSaving, wantWMIArg: 0x19000001, wantODVP0: 2, wantOK: true},
		{input: "power_saving", wantName: NamePowerSaving, wantWMIArg: 0x19000001, wantODVP0: 2, wantOK: true},
		{input: "quiet", wantName: NameQuiet, wantWMIArg: 0x19000000, wantODVP0: 3, wantOK: true},
		{input: "balanced", wantOK: false},
		{input: "cpu-boost", wantOK: false},
		{input: "", wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			spec, ok := Lookup(tt.input)
			if ok != tt.wantOK {
				t.Fatalf("Lookup(%q) ok = %v, want %v", tt.input, ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if spec.Name != tt.wantName || spec.WMIArg != tt.wantWMIArg || spec.ODVP0 != tt.wantODVP0 {
				t.Fatalf("Lookup(%q) = %+v, want name=%s arg=%#x odvp0=%d", tt.input, spec, tt.wantName, tt.wantWMIArg, tt.wantODVP0)
			}
		})
	}
}

func TestODVP0Name(t *testing.T) {
	tests := []struct {
		val    int
		want   string
		wantOK bool
	}{
		{val: 0, want: NameEntertainment, wantOK: true},
		{val: 1, want: NamePerformance, wantOK: true},
		{val: 2, want: NamePowerSaving, wantOK: true},
		{val: 3, want: NameQuiet, wantOK: true},
		{val: 4, want: NameCPUBoost, wantOK: true},
		{val: 5, want: "unknown", wantOK: false},
		{val: -1, want: "unknown", wantOK: false},
	}

	for _, tt := range tests {
		got, ok := ODVP0Name(tt.val)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("ODVP0Name(%d) = (%q, %v), want (%q, %v)", tt.val, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestControllerReadStatus(t *testing.T) {
	dir := t.TempDir()
	odvpPath := filepath.Join(dir, "odvp0")
	pl1Path := filepath.Join(dir, "constraint_0_power_limit_uw")

	if err := os.WriteFile(odvpPath, []byte("1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pl1Path, []byte("135000000\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ctrl := &Controller{
		odvp0Path: odvpPath,
		pl1Path:   pl1Path,
	}

	st := ctrl.Status()
	if !st.ODVP0Valid || st.ODVP0 != 1 || st.Profile != NamePerformance {
		t.Fatalf("unexpected ODVP0 status: %+v", st)
	}
	if !st.PL1Valid || st.PL1Watts != 135.0 {
		t.Fatalf("unexpected PL1 status: %+v", st)
	}

	formatted := FormatStatus(st, NamePerformance)
	for _, want := range []string{
		"EC Profile:    performance (odvp0=1)",
		"RAPL MMIO PL1: 135.0 W",
		"Saved Profile: performance",
	} {
		if !strings.Contains(formatted, want) {
			t.Errorf("FormatStatus missing %q in:\n%s", want, formatted)
		}
	}

	formattedUnsaved := FormatStatus(st, "")
	if !strings.Contains(formattedUnsaved, "Saved Profile: (none)") {
		t.Errorf("expected (none) when unsaved, got:\n%s", formattedUnsaved)
	}
}

func TestControllerReadErrors(t *testing.T) {
	dir := t.TempDir()
	badODVP := filepath.Join(dir, "odvp0")
	if err := os.WriteFile(badODVP, []byte("not-a-number\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ctrl := &Controller{
		odvp0Path: badODVP,
		pl1Path:   filepath.Join(dir, "missing-pl1"),
	}

	st := ctrl.Status()
	if st.ODVP0Valid || st.ODVP0Err == nil {
		t.Fatalf("expected invalid ODVP0 status, got %+v", st)
	}
	if st.PL1Valid || st.PL1Err == nil {
		t.Fatalf("expected invalid PL1 status, got %+v", st)
	}

	formatted := FormatStatus(st, "")
	if !strings.Contains(formatted, "EC Profile:    unavailable") || !strings.Contains(formatted, "RAPL MMIO PL1: unavailable") {
		t.Fatalf("expected unavailable markers, got:\n%s", formatted)
	}
}

func TestControllerSet(t *testing.T) {
	var calledMethod, calledArg int
	ctrl := &Controller{
		callWMBB: func(method, arg int) (int, error) {
			calledMethod = method
			calledArg = arg
			return 0x79, nil
		},
	}

	spec, err := ctrl.Set("performance")
	if err != nil {
		t.Fatalf("Set(performance) failed: %v", err)
	}
	if calledMethod != WMICmdSetPerfProfile || calledArg != 0x19000002 {
		t.Fatalf("called WMBB(%#x, %#x), want (%#x, 0x19000002)", calledMethod, calledArg, WMICmdSetPerfProfile)
	}
	if spec.Name != NamePerformance || spec.ODVP0 != 1 {
		t.Fatalf("unexpected spec: %+v", spec)
	}

	if _, err := ctrl.Set("bogus"); err == nil {
		t.Fatal("expected error for invalid profile name")
	}

	permCtrl := &Controller{
		callWMBB: func(method, arg int) (int, error) {
			return 0, os.ErrPermission
		},
	}
	_, err = permCtrl.Set("quiet")
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected wrapped ErrPermission, got: %v", err)
	}
}

func TestControllerVerifyODVP0(t *testing.T) {
	dir := t.TempDir()
	odvpPath := filepath.Join(dir, "odvp0")
	if err := os.WriteFile(odvpPath, []byte("1\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ctrl := &Controller{
		odvp0Path:      odvpPath,
		verifyAttempts: 2,
		verifyDelay:    0,
	}

	actual, matched, err := ctrl.VerifyODVP0(1)
	if err != nil || !matched || actual != 1 {
		t.Fatalf("VerifyODVP0(1) = (%d, %v, %v), want (1, true, nil)", actual, matched, err)
	}

	actual, matched, err = ctrl.VerifyODVP0(0)
	if err != nil || matched || actual != 1 {
		t.Fatalf("VerifyODVP0(0) = (%d, %v, %v), want (1, false, nil)", actual, matched, err)
	}
}
