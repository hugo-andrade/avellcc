package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hugo-andrade/avellcc/internal/config"
	"github.com/hugo-andrade/avellcc/internal/keyboard"
	"github.com/hugo-andrade/avellcc/internal/lightbar"
	"github.com/hugo-andrade/avellcc/internal/profile"
)

var (
	reloadProfileOnly bool
	reloadHIDOnly     bool
	reloadStateFile   string
)

var reloadCmd = &cobra.Command{
	Use:           "reload",
	Short:         "Reload saved keyboard, lightbar, and power profile state",
	Args:          cobra.NoArgs,
	RunE:          runReload,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func init() {
	f := reloadCmd.Flags()
	f.BoolVar(&reloadProfileOnly, "profile-only", false, "Reload only the saved EC power profile (requires root)")
	f.BoolVar(&reloadHIDOnly, "hid-only", false, "Reload only saved keyboard and lightbar HID state")
	f.StringVar(&reloadStateFile, "state-file", "", "Path to state.json (defaults to user config path)")

	rootCmd.AddCommand(reloadCmd)
}

func validateReloadArgs(profileOnly, hidOnly bool) error {
	if profileOnly && hidOnly {
		return fmt.Errorf("--profile-only and --hid-only cannot be used together")
	}
	return nil
}

func runReload(cmd *cobra.Command, args []string) error {
	if err := validateReloadArgs(reloadProfileOnly, reloadHIDOnly); err != nil {
		return err
	}

	statePath := resolveStatePath(reloadStateFile)
	bundle := config.LoadStateBundleFrom(statePath)
	if len(bundle) == 0 {
		if reloadProfileOnly {
			fmt.Println("No saved power profile found.")
		} else {
			fmt.Println("No saved state found.")
		}
		return nil
	}

	reloaded := false

	// EC power profile
	if !reloadHIDOnly {
		if savedProfile, ok := config.GetString(bundle, "profile"); ok && savedProfile != "" {
			applied, err := reloadPowerProfile(profile.NewController(), savedProfile, reloadProfileOnly, os.Geteuid())
			if err != nil {
				return err
			}
			if applied {
				reloaded = true
			}
		}
	}

	if !reloadProfileOnly {
		// Keyboard
		if kbState, ok := bundle["keyboard"].(map[string]any); ok && len(kbState) > 0 {
			ctrl := keyboard.NewITE8295(nil)
			if err := ctrl.Open(); err != nil {
				fmt.Printf("Keyboard: %v, skipping.\n", err)
			} else {
				reloadKeyboardState(ctrl, kbState)
				_ = ctrl.Close()
				fmt.Println("Keyboard reloaded.")
				reloaded = true
			}
		}

		// Lightbar
		if lbState, ok := bundle["lightbar"].(map[string]any); ok && len(lbState) > 0 {
			if err := restoreLightbarState(lbState, nil); err != nil {
				fmt.Printf("Lightbar: %v, skipping.\n", err)
			} else {
				fmt.Println("Lightbar reloaded.")
				reloaded = true
			}
		}
	}

	if !reloaded {
		if reloadProfileOnly {
			fmt.Println("No saved power profile found.")
		} else {
			fmt.Println("No saved state found.")
		}
	}

	return nil
}

func reloadPowerProfile(ctrl *profile.Controller, savedProfile string, strict bool, euid int) (bool, error) {
	if euid != 0 && !strict {
		st := ctrl.Status()
		if spec, ok := profile.Lookup(savedProfile); ok && st.ODVP0Valid && st.ODVP0 == spec.ODVP0 {
			fmt.Printf("Profile already active (%s, odvp0=%d).\n", spec.Name, st.ODVP0)
			return true, nil
		}
		fmt.Println("Profile: requires root privileges (run with sudo/root), skipping.")
		return false, nil
	}

	spec, err := ctrl.Set(savedProfile)
	if err != nil {
		if strict {
			return false, err
		}
		fmt.Printf("Profile: %v, skipping.\n", err)
		return false, nil
	}

	if actual, matched, verr := ctrl.VerifyODVP0(spec.ODVP0); verr != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not verify odvp0: %v\n", verr)
		fmt.Printf("Profile reloaded (%s).\n", spec.Name)
	} else if !matched {
		actualName, _ := profile.ODVP0Name(actual)
		fmt.Fprintf(os.Stderr, "Warning: expected odvp0=%d (%s), but read odvp0=%d (%s)\n", spec.ODVP0, spec.Name, actual, actualName)
		fmt.Printf("Profile reloaded (%s).\n", spec.Name)
	} else {
		fmt.Printf("Profile reloaded (%s, odvp0=%d).\n", spec.Name, actual)
	}
	return true, nil
}

func reloadKeyboardState(ctrl *keyboard.ITE8295, kbState map[string]any) {
	mode, _ := kbState["mode"].(string)
	switch mode {
	case "off":
		_ = ctrl.Off()
	case "effect":
		effect, _ := kbState["effect"].(string)
		if effect != "" {
			speed := 3
			if s, ok := config.GetInt(kbState, "speed"); ok {
				speed = s
			}
			if animID, ok := keyboard.EffectNames[strings.ToLower(effect)]; ok {
				_ = ctrl.SetHWAnimation(animID)
			} else {
				swName := strings.ToLower(effect)
				if !strings.HasPrefix(swName, "sw_") {
					swName = "sw_" + swName
				}
				if fn, ok := keyboard.SoftwareEffects[swName]; ok {
					runner := keyboard.NewEffectRunner(ctrl, 30)
					opts := keyboard.DefaultEffectOpts()
					opts.Speed = speed
					runner.Start(fn, opts)
				}
			}
		}
	case "static":
		if colorArr, ok := kbState["color"].([]any); ok && len(colorArr) == 3 {
			r, _ := config.GetInt(map[string]any{"v": colorArr[0]}, "v")
			g, _ := config.GetInt(map[string]any{"v": colorArr[1]}, "v")
			b, _ := config.GetInt(map[string]any{"v": colorArr[2]}, "v")
			_ = ctrl.SetAllKeys(byte(r), byte(g), byte(b))
		}
	case "profile":
		profilePath, _ := kbState["profile"].(string)
		if profilePath != "" {
			_, _ = loadProfile(ctrl, profilePath)
		}
	}

	if brightness, ok := config.GetInt(kbState, "brightness"); ok {
		_ = ctrl.SetBrightness(brightness)
	}

	if perKey, ok := kbState["per_key"].(map[string]any); ok {
		keymap := keyboard.LoadKeymap()
		for keyName, colorVal := range perKey {
			if colorArr, ok := colorVal.([]any); ok && len(colorArr) == 3 {
				pos, found := keyboard.GetKeyPosition(keyName, keymap)
				if found {
					r, _ := config.GetInt(map[string]any{"v": colorArr[0]}, "v")
					g, _ := config.GetInt(map[string]any{"v": colorArr[1]}, "v")
					b, _ := config.GetInt(map[string]any{"v": colorArr[2]}, "v")
					_ = ctrl.SetKeyColor(pos[0], pos[1], byte(r), byte(g), byte(b))
				}
			}
		}
	}
}

func restoreLightbarState(lbState map[string]any, ctrl *lightbar.ITE8911) error {
	if lbState == nil {
		return nil
	}

	state := config.MergeLightbarState(lbState, nil)
	ownsCtrl := ctrl == nil
	if ctrl == nil {
		ctrl = lightbar.NewITE8911(nil)
		if err := ctrl.Open(); err != nil {
			return err
		}
	}
	if ownsCtrl {
		defer func() { _ = ctrl.Close() }()
	}

	mode, _ := state["mode"].(string)
	if mode == "off" {
		return ctrl.X58Off()
	}

	var effectCode *byte
	var colorID *byte
	var brightness *int
	var speed *byte

	if ec, ok := config.GetInt(state, "effect_code"); ok {
		b := byte(ec)
		effectCode = &b
	}
	if ci, ok := config.GetInt(state, "color_id"); ok {
		b := byte(ci)
		colorID = &b
	}
	if br, ok := config.GetInt(state, "brightness"); ok {
		brightness = &br
	}
	if sp, ok := config.GetInt(state, "speed"); ok {
		b := byte(sp)
		speed = &b
	}

	return ctrl.X58Apply(effectCode, colorID, brightness, speed)
}
