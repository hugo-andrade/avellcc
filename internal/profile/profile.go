// Package profile provides Clevo EC power profile monitoring and switching.
package profile

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hugo-andrade/avellcc/internal/acpi"
)

const (
	// WMICmdSetPerfProfile is the Clevo WMI WMBB command for performance profile options
	// (CLEVO_CMD_OPT_SUB_SET_PERF_PROF = 0x19 in the high byte of arg).
	WMICmdSetPerfProfile = 0x79

	// DefaultODVP0Path is the Intel DPTF OEM variable exposed by Clevo EC for active profile.
	DefaultODVP0Path = "/sys/devices/platform/INTC1042:00/odvp0"

	// DefaultRAPLMMIOPL1Path is the Intel RAPL MMIO PL1 limit in microwatts.
	DefaultRAPLMMIOPL1Path = "/sys/class/powercap/intel-rapl-mmio:0/constraint_0_power_limit_uw"

	// Canonical Clevo EC power profile names.
	NamePerformance   = "performance"
	NameEntertainment = "entertainment"
	NamePowerSaving   = "powersaving"
	NameQuiet         = "quiet"
	NameCPUBoost      = "cpu-boost"

	defaultVerifyAttempts = 5
	defaultVerifyDelay    = 50 * time.Millisecond
)

// Spec describes a settable Clevo EC power profile.
type Spec struct {
	Name        string
	WMIArg      int
	ODVP0       int
	Description string
}

var specs = []Spec{
	{
		Name:        NamePerformance,
		WMIArg:      0x19000002,
		ODVP0:       1,
		Description: "Performance (PL1 70-135 W, TCC offset 8)",
	},
	{
		Name:        NameEntertainment,
		WMIArg:      0x19000003,
		ODVP0:       0,
		Description: "Entertainment (PL1 46 W, TCC offset 13, boot default)",
	},
	{
		Name:        NamePowerSaving,
		WMIArg:      0x19000001,
		ODVP0:       2,
		Description: "Power Saving (PL1 28 W)",
	},
	{
		Name:        NameQuiet,
		WMIArg:      0x19000000,
		ODVP0:       3,
		Description: "Quiet (PL1 28 W)",
	},
}

var odvp0Names = map[int]string{
	0: NameEntertainment,
	1: NamePerformance,
	2: NamePowerSaving,
	3: NameQuiet,
	4: NameCPUBoost,
}

// ValidNames returns the canonical names of all settable power profiles.
func ValidNames() []string {
	names := make([]string, len(specs))
	for i, s := range specs {
		names[i] = s.Name
	}
	return names
}

// Lookup resolves a profile name (case-insensitive, with common aliases) to its Spec.
func Lookup(name string) (Spec, bool) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	normalized = strings.ReplaceAll(normalized, "-", "")
	normalized = strings.ReplaceAll(normalized, "_", "")
	for _, s := range specs {
		if s.Name == normalized {
			return s, true
		}
	}
	return Spec{}, false
}

// ODVP0Name maps a raw Clevo EC odvp0 integer value to its profile name.
func ODVP0Name(val int) (string, bool) {
	name, ok := odvp0Names[val]
	if !ok {
		return "unknown", false
	}
	return name, true
}

// Status holds live EC power profile and RAPL MMIO PL1 telemetry.
type Status struct {
	ODVP0      int
	ODVP0Valid bool
	Profile    string
	ODVP0Err   error
	PL1Watts   float64
	PL1Valid   bool
	PL1Err     error
}

// Controller reads live EC profile telemetry and switches profiles via ACPI WMI.
type Controller struct {
	callWMBB       func(method, arg int) (int, error)
	odvp0Path      string
	pl1Path        string
	verifyAttempts int
	verifyDelay    time.Duration
}

// Options configures a Controller with custom sysfs paths or ACPI call hooks.
type Options struct {
	CallWMBB       func(method, arg int) (int, error)
	ODVP0Path      string
	PL1Path        string
	VerifyAttempts int
	VerifyDelay    time.Duration
}

// NewController creates a Controller backed by sysfs and /proc/acpi/call.
func NewController() *Controller {
	return NewControllerWithOptions(Options{})
}

// NewControllerWithOptions creates a Controller with optional overrides for defaults.
func NewControllerWithOptions(opts Options) *Controller {
	c := &Controller{
		callWMBB:       acpi.CallWMBB,
		odvp0Path:      DefaultODVP0Path,
		pl1Path:        DefaultRAPLMMIOPL1Path,
		verifyAttempts: defaultVerifyAttempts,
		verifyDelay:    defaultVerifyDelay,
	}
	if opts.CallWMBB != nil {
		c.callWMBB = opts.CallWMBB
	}
	if opts.ODVP0Path != "" {
		c.odvp0Path = opts.ODVP0Path
	}
	if opts.PL1Path != "" {
		c.pl1Path = opts.PL1Path
	}
	if opts.VerifyAttempts > 0 {
		c.verifyAttempts = opts.VerifyAttempts
	}
	if opts.VerifyDelay > 0 {
		c.verifyDelay = opts.VerifyDelay
	}
	return c
}

// Set applies the named Clevo EC power profile using the default controller.
func Set(name string) (Spec, error) {
	return NewController().Set(name)
}

// Set applies the named Clevo EC power profile via WMI 0x79.
func (c *Controller) Set(name string) (Spec, error) {
	spec, ok := Lookup(name)
	if !ok {
		return Spec{}, fmt.Errorf("unknown profile %q (valid: %s)", name, strings.Join(ValidNames(), ", "))
	}
	if _, err := c.callWMBB(WMICmdSetPerfProfile, spec.WMIArg); err != nil {
		return Spec{}, fmt.Errorf("failed to set profile %q: %w", spec.Name, err)
	}
	return spec, nil
}

// ReadODVP0 reads the live EC odvp0 value and maps it to a profile name (no root required).
func (c *Controller) ReadODVP0() (int, string, error) {
	data, err := os.ReadFile(c.odvp0Path)
	if err != nil {
		return 0, "", err
	}
	raw := strings.TrimSpace(string(data))
	val, err := strconv.Atoi(raw)
	if err != nil {
		return 0, "", fmt.Errorf("parse odvp0 %q: %w", raw, err)
	}
	name, _ := ODVP0Name(val)
	return val, name, nil
}

// VerifyODVP0 checks that live odvp0 matches expected, retrying briefly while EC settles.
func (c *Controller) VerifyODVP0(expected int) (int, bool, error) {
	attempts := c.verifyAttempts
	if attempts < 1 {
		attempts = 1
	}
	var lastVal int
	for i := 0; i < attempts; i++ {
		val, _, err := c.ReadODVP0()
		if err != nil {
			return 0, false, err
		}
		lastVal = val
		if val == expected {
			return val, true, nil
		}
		if i < attempts-1 && c.verifyDelay > 0 {
			time.Sleep(c.verifyDelay)
		}
	}
	return lastVal, false, nil
}

// ReadPL1Watts reads the live Intel RAPL MMIO PL1 constraint in watts (no root required).
func (c *Controller) ReadPL1Watts() (float64, error) {
	data, err := os.ReadFile(c.pl1Path)
	if err != nil {
		return 0, err
	}
	raw := strings.TrimSpace(string(data))
	uw, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse PL1 %q: %w", raw, err)
	}
	return float64(uw) / 1_000_000.0, nil
}

// Status reads live EC profile and RAPL MMIO PL1 telemetry without requiring root.
func (c *Controller) Status() Status {
	var st Status
	if val, name, err := c.ReadODVP0(); err == nil {
		st.ODVP0 = val
		st.Profile = name
		st.ODVP0Valid = true
	} else {
		st.ODVP0Err = err
	}

	if watts, err := c.ReadPL1Watts(); err == nil {
		st.PL1Watts = watts
		st.PL1Valid = true
	} else {
		st.PL1Err = err
	}
	return st
}

// FormatStatus formats live EC profile status and saved profile for CLI display.
func FormatStatus(st Status, savedProfile string) string {
	var lines []string

	if st.ODVP0Valid {
		lines = append(lines, fmt.Sprintf("EC Profile:    %s (odvp0=%d)", st.Profile, st.ODVP0))
	} else {
		lines = append(lines, fmt.Sprintf("EC Profile:    unavailable (%v)", st.ODVP0Err))
	}

	if st.PL1Valid {
		lines = append(lines, fmt.Sprintf("RAPL MMIO PL1: %.1f W", st.PL1Watts))
	} else {
		lines = append(lines, fmt.Sprintf("RAPL MMIO PL1: unavailable (%v)", st.PL1Err))
	}

	if savedProfile != "" {
		lines = append(lines, fmt.Sprintf("Saved Profile: %s", savedProfile))
	} else {
		lines = append(lines, "Saved Profile: (none)")
	}

	return strings.Join(lines, "\n")
}
