// Package acpi provides Clevo WMI ACPI call helpers via /proc/acpi/call.
package acpi

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// CallPath is the procfs entry exposed by the acpi_call kernel module.
const CallPath = "/proc/acpi/call"

// Available reports whether /proc/acpi/call exists on this system.
func Available() bool {
	_, err := os.Stat(CallPath)
	return err == nil
}

// FormatWMBB formats a Clevo \_SB.WMI.WMBB command string for /proc/acpi/call.
func FormatWMBB(method, arg int) string {
	return fmt.Sprintf("\\_SB.WMI.WMBB 0x00 %#x %#x", method, arg)
}

// ParseResult parses the response read back from /proc/acpi/call.
func ParseResult(data []byte) (int, error) {
	result := strings.TrimSpace(strings.ReplaceAll(string(data), "\x00", ""))
	if strings.HasPrefix(result, "Error:") {
		return 0, fmt.Errorf("acpi_call failed: %s", result)
	}
	if !strings.HasPrefix(result, "0x") && !strings.HasPrefix(result, "0X") {
		return 0, nil
	}
	val, err := strconv.ParseInt(result[2:], 16, 64)
	if err != nil {
		return 0, fmt.Errorf("acpi_call parse '%s': %w", result, err)
	}
	return int(val), nil
}

// CallWMBB invokes \_SB.WMI.WMBB 0x00 <method> <arg> via /proc/acpi/call.
func CallWMBB(method, arg int) (int, error) {
	return CallWMBBTo(CallPath, method, arg)
}

// CallWMBBTo invokes \_SB.WMI.WMBB 0x00 <method> <arg> via the given acpi_call path.
func CallWMBBTo(path string, method, arg int) (int, error) {
	cmd := FormatWMBB(method, arg)
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, fmt.Errorf("acpi_call unavailable at %s (load with: sudo modprobe acpi_call): %w", path, err)
		}
		if errors.Is(err, os.ErrPermission) {
			return 0, fmt.Errorf("permission denied accessing %s (run with sudo or as root): %w", path, err)
		}
		return 0, fmt.Errorf("acpi_call open: %w", err)
	}
	_, writeErr := f.WriteString(cmd)
	closeErr := f.Close()
	if writeErr != nil {
		return 0, fmt.Errorf("acpi_call write: %w", writeErr)
	}
	if closeErr != nil {
		return 0, fmt.Errorf("acpi_call close: %w", closeErr)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return 0, fmt.Errorf("permission denied reading %s (run with sudo or as root): %w", path, err)
		}
		return 0, fmt.Errorf("acpi_call read: %w", err)
	}
	return ParseResult(data)
}
