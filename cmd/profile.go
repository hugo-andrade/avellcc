package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hugo-andrade/avellcc/internal/config"
	"github.com/hugo-andrade/avellcc/internal/profile"
)

const (
	profileActionStatus = "status"
	profileActionSet    = "set"
)

var (
	profileNoSave    bool
	profileStateFile string
)

var profileCmd = &cobra.Command{
	Use:           "profile [status|performance|entertainment|powersaving|quiet]",
	Aliases:       []string{"prof"},
	Short:         "View or set Clevo EC power profile",
	Long:          "View live Clevo EC power profile status or switch between performance, entertainment, powersaving, and quiet profiles.",
	Args:          cobra.MaximumNArgs(1),
	RunE:          runProfile,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func init() {
	f := profileCmd.Flags()
	f.BoolVar(&profileNoSave, "no-save", false, "Apply profile without saving to state.json")
	f.StringVar(&profileStateFile, "state-file", "", "Path to state.json (defaults to user config path)")

	rootCmd.AddCommand(profileCmd)
}

func resolveStatePath(override string) string {
	if strings.TrimSpace(override) != "" {
		return override
	}
	return config.StateFile()
}

func validateProfileArgs(args []string, noSave bool) (string, profile.Spec, error) {
	if len(args) > 1 {
		return "", profile.Spec{}, fmt.Errorf("accepts at most 1 arg(s), received %d", len(args))
	}

	if len(args) == 0 || strings.EqualFold(strings.TrimSpace(args[0]), profileActionStatus) {
		if noSave {
			return "", profile.Spec{}, fmt.Errorf("--no-save cannot be used when viewing profile status")
		}
		return profileActionStatus, profile.Spec{}, nil
	}

	spec, ok := profile.Lookup(args[0])
	if !ok {
		return "", profile.Spec{}, fmt.Errorf("unknown profile %q (valid: %s, %s)", args[0], profileActionStatus, strings.Join(profile.ValidNames(), ", "))
	}
	return profileActionSet, spec, nil
}

func runProfile(cmd *cobra.Command, args []string) error {
	action, spec, err := validateProfileArgs(args, profileNoSave)
	if err != nil {
		return err
	}

	statePath := resolveStatePath(profileStateFile)
	ctrl := profile.NewController()

	if action == profileActionStatus {
		st := ctrl.Status()
		bundle := config.LoadStateBundleFrom(statePath)
		saved, _ := config.GetString(bundle, "profile")
		fmt.Println(profile.FormatStatus(st, saved))
		return nil
	}

	applied, err := ctrl.Set(spec.Name)
	if err != nil {
		return err
	}

	if actual, matched, verr := ctrl.VerifyODVP0(applied.ODVP0); verr != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not verify odvp0: %v\n", verr)
	} else if !matched {
		actualName, _ := profile.ODVP0Name(actual)
		fmt.Fprintf(os.Stderr, "Warning: expected odvp0=%d (%s), but read odvp0=%d (%s)\n", applied.ODVP0, applied.Name, actual, actualName)
	}

	if !profileNoSave {
		if err := config.SaveProfileStateTo(statePath, applied.Name); err != nil {
			return fmt.Errorf("profile applied, but failed to save state to %s: %w", statePath, err)
		}
	}

	if watts, pl1Err := ctrl.ReadPL1Watts(); pl1Err == nil {
		fmt.Printf("EC profile set to %s (odvp0=%d, PL1=%.1f W).\n", applied.Name, applied.ODVP0, watts)
	} else {
		fmt.Printf("EC profile set to %s (odvp0=%d).\n", applied.Name, applied.ODVP0)
	}
	return nil
}
