package acpi

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatWMBB(t *testing.T) {
	tests := []struct {
		name   string
		method int
		arg    int
		want   string
	}{
		{
			name:   "performance profile",
			method: 0x79,
			arg:    0x19000002,
			want:   `\_SB.WMI.WMBB 0x00 0x79 0x19000002`,
		},
		{
			name:   "entertainment profile",
			method: 0x79,
			arg:    0x19000003,
			want:   `\_SB.WMI.WMBB 0x00 0x79 0x19000003`,
		},
		{
			name:   "powersaving profile",
			method: 0x79,
			arg:    0x19000001,
			want:   `\_SB.WMI.WMBB 0x00 0x79 0x19000001`,
		},
		{
			name:   "quiet profile",
			method: 0x79,
			arg:    0x19000000,
			want:   `\_SB.WMI.WMBB 0x00 0x79 0x19000000`,
		},
		{
			name:   "fan auto",
			method: 0x69,
			arg:    0x0F,
			want:   `\_SB.WMI.WMBB 0x00 0x69 0xf`,
		},
		{
			name:   "fan read zero arg",
			method: 0x63,
			arg:    0,
			want:   `\_SB.WMI.WMBB 0x00 0x63 0x0`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FormatWMBB(tt.method, tt.arg); got != tt.want {
				t.Fatalf("FormatWMBB(%#x, %#x) = %q, want %q", tt.method, tt.arg, got, tt.want)
			}
		})
	}
}

func TestParseResult(t *testing.T) {
	tests := []struct {
		name    string
		input   []byte
		want    int
		wantErr bool
	}{
		{name: "hex with NUL", input: []byte("0x79\x00"), want: 0x79},
		{name: "hex with newline", input: []byte("0x79\n"), want: 0x79},
		{name: "hex with NUL and newline", input: []byte("0x1a2b\x00\n"), want: 0x1a2b},
		{name: "zero hex", input: []byte("0x0\x00"), want: 0},
		{name: "non-hex status", input: []byte("not called\x00"), want: 0},
		{name: "acpi error", input: []byte("Error: AE_NOT_FOUND\x00"), wantErr: true},
		{name: "invalid hex", input: []byte("0xZZZZ\x00"), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseResult(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseResult(%q) err = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Fatalf("ParseResult(%q) = %#x, want %#x", tt.input, got, tt.want)
			}
		})
	}
}

func TestCallWMBBToErrors(t *testing.T) {
	t.Run("missing path suggests modprobe", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "nonexistent-acpi-call")
		_, err := CallWMBBTo(missing, 0x79, 0x19000002)
		if err == nil {
			t.Fatal("expected error for missing path")
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected ErrNotExist, got: %v", err)
		}
		if !strings.Contains(err.Error(), "modprobe acpi_call") {
			t.Fatalf("expected modprobe hint in error, got: %v", err)
		}
	})

	t.Run("permission denied suggests sudo/root", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("permission test requires non-root user")
		}
		roFile := filepath.Join(t.TempDir(), "acpi_call")
		if err := os.WriteFile(roFile, nil, 0444); err != nil {
			t.Fatal(err)
		}
		_, err := CallWMBBTo(roFile, 0x79, 0x19000002)
		if err == nil {
			t.Fatal("expected permission error")
		}
		if !errors.Is(err, os.ErrPermission) {
			t.Fatalf("expected ErrPermission, got: %v", err)
		}
		if !strings.Contains(err.Error(), "sudo") {
			t.Fatalf("expected sudo/root hint in error, got: %v", err)
		}
	})
}
