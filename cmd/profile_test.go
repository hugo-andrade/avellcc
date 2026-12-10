package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/hugo-andrade/avellcc/internal/profile"
)

func TestValidateProfileArgs(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		noSave     bool
		wantAction string
		wantName   string
		wantErr    bool
	}{
		{name: "no args defaults to status", args: nil, wantAction: profileActionStatus},
		{name: "explicit status", args: []string{"status"}, wantAction: profileActionStatus},
		{name: "uppercase status", args: []string{"STATUS"}, wantAction: profileActionStatus},
		{name: "no-save rejected for status", args: []string{"status"}, noSave: true, wantErr: true},
		{name: "no-save rejected for implicit status", args: nil, noSave: true, wantErr: true},
		{name: "performance", args: []string{profile.NamePerformance}, wantAction: profileActionSet, wantName: profile.NamePerformance},
		{name: "entertainment", args: []string{"entertainment"}, wantAction: profileActionSet, wantName: profile.NameEntertainment},
		{name: "powersaving", args: []string{"powersaving"}, wantAction: profileActionSet, wantName: profile.NamePowerSaving},
		{name: "power-saving alias", args: []string{"power-saving"}, wantAction: profileActionSet, wantName: profile.NamePowerSaving},
		{name: "quiet with no-save", args: []string{"quiet"}, noSave: true, wantAction: profileActionSet, wantName: profile.NameQuiet},
		{name: "unknown profile", args: []string{"turbo"}, wantErr: true},
		{name: "too many args", args: []string{"performance", "extra"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			action, spec, err := validateProfileArgs(tt.args, tt.noSave)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateProfileArgs(%v, %v) err = %v, wantErr %v", tt.args, tt.noSave, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if action != tt.wantAction {
				t.Fatalf("action = %q, want %q", action, tt.wantAction)
			}
			if tt.wantName != "" && spec.Name != tt.wantName {
				t.Fatalf("spec.Name = %q, want %q", spec.Name, tt.wantName)
			}
		})
	}
}

func TestValidateReloadArgs(t *testing.T) {
	if err := validateReloadArgs(false, false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := validateReloadArgs(true, false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := validateReloadArgs(false, true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := validateReloadArgs(true, true); err == nil {
		t.Fatal("expected error when both --profile-only and --hid-only are set")
	}
}

func TestReloadPowerProfile(t *testing.T) {
	dir := t.TempDir()
	odvpPath := filepath.Join(dir, "odvp0")
	if err := os.WriteFile(odvpPath, []byte("1\n"), 0644); err != nil {
		t.Fatal(err)
	}

	t.Run("non-root non-strict sees already active profile", func(t *testing.T) {
		called := false
		ctrl := profile.NewControllerWithOptions(profile.Options{
			ODVP0Path: odvpPath,
			CallWMBB: func(method, arg int) (int, error) {
				called = true
				return 0x79, nil
			},
		})
		applied, err := reloadPowerProfile(ctrl, profile.NamePerformance, false, 1000)
		if err != nil || !applied || called {
			t.Fatalf("got applied=%v err=%v called=%v, want applied=true err=nil called=false", applied, err, called)
		}
	})

	t.Run("non-root non-strict skips gracefully when profile differs", func(t *testing.T) {
		called := false
		ctrl := profile.NewControllerWithOptions(profile.Options{
			ODVP0Path: odvpPath,
			CallWMBB: func(method, arg int) (int, error) {
				called = true
				return 0x79, nil
			},
		})
		applied, err := reloadPowerProfile(ctrl, "quiet", false, 1000)
		if err != nil || applied || called {
			t.Fatalf("got applied=%v err=%v called=%v, want applied=false err=nil called=false", applied, err, called)
		}
	})

	t.Run("root strict applies via WMBB and verifies odvp0", func(t *testing.T) {
		var gotMethod, gotArg int
		ctrl := profile.NewControllerWithOptions(profile.Options{
			ODVP0Path:      odvpPath,
			VerifyAttempts: 1,
			CallWMBB: func(method, arg int) (int, error) {
				gotMethod = method
				gotArg = arg
				return 0x79, nil
			},
		})
		applied, err := reloadPowerProfile(ctrl, profile.NamePerformance, true, 0)
		if err != nil || !applied {
			t.Fatalf("got applied=%v err=%v, want applied=true err=nil", applied, err)
		}
		if gotMethod != profile.WMICmdSetPerfProfile || gotArg != 0x19000002 {
			t.Fatalf("called WMBB(%#x, %#x), want (0x79, 0x19000002)", gotMethod, gotArg)
		}
	})

	t.Run("strict propagates WMBB error", func(t *testing.T) {
		ctrl := profile.NewControllerWithOptions(profile.Options{
			ODVP0Path: odvpPath,
			CallWMBB: func(method, arg int) (int, error) {
				return 0, os.ErrPermission
			},
		})
		applied, err := reloadPowerProfile(ctrl, profile.NamePerformance, true, 1000)
		if applied || !errors.Is(err, os.ErrPermission) {
			t.Fatalf("got applied=%v err=%v, want applied=false err=ErrPermission", applied, err)
		}
	})
}
