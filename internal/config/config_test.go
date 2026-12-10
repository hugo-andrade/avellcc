package config

import (
	"encoding/json"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"testing"
)

const (
	testModeKey       = "mode"
	testModeOff       = "off"
	testProfilePerf   = "performance"
	testUserHugo      = "hugo"
	testEnvSudoUser   = "SUDO_USER"
	testHugoConfigDir = "/home/hugo/.config/avellcc"
)

func TestStateBundleJSONBackwardCompat(t *testing.T) {
	t.Run("legacy keyboard and lightbar without profile", func(t *testing.T) {
		raw := `{"keyboard":{"mode":"off"},"lightbar":{"mode":"off"}}`
		var bundle StateBundle
		if err := json.Unmarshal([]byte(raw), &bundle); err != nil {
			t.Fatalf("Unmarshal failed: %v", err)
		}
		if bundle.Profile != "" {
			t.Fatalf("expected empty profile, got %q", bundle.Profile)
		}
		if bundle.Keyboard[testModeKey] != testModeOff || bundle.Lightbar[testModeKey] != testModeOff {
			t.Fatalf("unexpected bundle: %+v", bundle)
		}

		out, err := json.Marshal(bundle)
		if err != nil {
			t.Fatalf("Marshal failed: %v", err)
		}
		var roundtrip map[string]any
		if err := json.Unmarshal(out, &roundtrip); err != nil {
			t.Fatalf("roundtrip Unmarshal failed: %v", err)
		}
		if _, hasProfile := roundtrip[stateKeyProfile]; hasProfile {
			t.Fatalf("expected profile to be omitted when empty, got: %s", string(out))
		}
	})

	t.Run("bundle with profile", func(t *testing.T) {
		bundle := StateBundle{
			Keyboard: map[string]any{testModeKey: testModeOff},
			Lightbar: map[string]any{testModeKey: testModeOff},
			Profile:  testProfilePerf,
		}
		out, err := json.Marshal(bundle)
		if err != nil {
			t.Fatalf("Marshal failed: %v", err)
		}
		var decoded StateBundle
		if err := json.Unmarshal(out, &decoded); err != nil {
			t.Fatalf("Unmarshal failed: %v", err)
		}
		if decoded.Profile != testProfilePerf {
			t.Fatalf("Profile = %q, want %s", decoded.Profile, testProfilePerf)
		}
		if decoded.Keyboard[testModeKey] != testModeOff || decoded.Lightbar[testModeKey] != testModeOff {
			t.Fatalf("keyboard/lightbar lost during roundtrip: %+v", decoded)
		}
	})
}

func TestStateBundleFilePersistence(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")

	// Start with existing pre-profile state.json format.
	initial := "{\n  \"keyboard\": {\n    \"mode\": \"off\"\n  },\n  \"lightbar\": {\n    \"mode\": \"off\"\n  }\n}"
	if err := os.WriteFile(statePath, []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}

	// Saving profile must preserve keyboard and lightbar.
	if err := SaveProfileStateTo(statePath, testProfilePerf); err != nil {
		t.Fatalf("SaveProfileStateTo failed: %v", err)
	}

	bundle := LoadStateBundleFrom(statePath)
	if prof, ok := GetString(bundle, stateKeyProfile); !ok || prof != testProfilePerf {
		t.Fatalf("expected saved profile %s, got %q (ok=%v)", testProfilePerf, prof, ok)
	}
	kb, _ := bundle[stateKeyKeyboard].(map[string]any)
	lb, _ := bundle[stateKeyLightbar].(map[string]any)
	if kb[testModeKey] != testModeOff || lb[testModeKey] != testModeOff {
		t.Fatalf("keyboard/lightbar corrupted: %+v", bundle)
	}

	// Updating keyboard/lightbar via SaveStateBundleTo must preserve profile.
	bundle[stateKeyLightbar] = map[string]any{testModeKey: "active", "brightness": float64(3)}
	if err := SaveStateBundleTo(statePath, bundle); err != nil {
		t.Fatalf("SaveStateBundleTo failed: %v", err)
	}

	reloaded := LoadStateBundleFrom(statePath)
	if prof, ok := GetString(reloaded, stateKeyProfile); !ok || prof != testProfilePerf {
		t.Fatalf("profile lost after SaveStateBundleTo: %+v", reloaded)
	}
}

func TestLoadStateBundleSchemas(t *testing.T) {
	t.Run("profile-only state.json", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "state.json")
		if err := os.WriteFile(path, []byte(`{"profile":"performance"}`), 0644); err != nil {
			t.Fatal(err)
		}
		bundle := LoadStateBundleFrom(path)
		if prof, ok := GetString(bundle, stateKeyProfile); !ok || prof != testProfilePerf {
			t.Fatalf("expected profile=%s, got %+v", testProfilePerf, bundle)
		}
		if _, hasKB := bundle[stateKeyKeyboard]; hasKB {
			t.Fatalf("profile-only state misclassified as keyboard: %+v", bundle)
		}
	})

	t.Run("legacy keyboard-only schema", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "state.json")
		if err := os.WriteFile(path, []byte(`{"mode":"off"}`), 0644); err != nil {
			t.Fatal(err)
		}
		bundle := LoadStateBundleFrom(path)
		kb, ok := bundle[stateKeyKeyboard].(map[string]any)
		if !ok || kb[testModeKey] != testModeOff {
			t.Fatalf("expected legacy keyboard wrapper, got %+v", bundle)
		}
	})
}

func TestResolveConfigDirElevation(t *testing.T) {
	hugo := &user.User{
		Uid:      "1000",
		Gid:      "1000",
		Username: testUserHugo,
		HomeDir:  "/home/hugo",
	}
	lookupUser := func(name string) (*user.User, error) {
		if name == testUserHugo {
			return hugo, nil
		}
		return nil, errors.New("not found")
	}
	lookupUID := func(uid string) (*user.User, error) {
		if uid == "1000" {
			return hugo, nil
		}
		return nil, errors.New("not found")
	}
	rootConfigDir := func() (string, error) { return "/root/.config", nil }
	userConfigDir := func() (string, error) { return "/home/hugo/.config", nil }

	t.Run("non-root uses UserConfigDir", func(t *testing.T) {
		env := map[string]string{testEnvSudoUser: testUserHugo}
		got := resolveConfigDir(1000, func(k string) string { return env[k] }, userConfigDir, lookupUser, lookupUID)
		if got != testHugoConfigDir {
			t.Fatalf("got %q, want %s", got, testHugoConfigDir)
		}
	})

	t.Run("root via sudo resolves invoking user config dir", func(t *testing.T) {
		env := map[string]string{testEnvSudoUser: testUserHugo, "XDG_CONFIG_HOME": "/root/.config"}
		got := resolveConfigDir(0, func(k string) string { return env[k] }, rootConfigDir, lookupUser, lookupUID)
		if got != testHugoConfigDir {
			t.Fatalf("got %q, want %s", got, testHugoConfigDir)
		}
	})

	t.Run("root via pkexec resolves invoking user config dir", func(t *testing.T) {
		env := map[string]string{"PKEXEC_UID": "1000"}
		got := resolveConfigDir(0, func(k string) string { return env[k] }, rootConfigDir, lookupUser, lookupUID)
		if got != testHugoConfigDir {
			t.Fatalf("got %q, want %s", got, testHugoConfigDir)
		}
	})

	t.Run("root via sudo respects user-scoped XDG_CONFIG_HOME", func(t *testing.T) {
		env := map[string]string{testEnvSudoUser: testUserHugo, "XDG_CONFIG_HOME": "/home/hugo/.xdg"}
		got := resolveConfigDir(0, func(k string) string { return env[k] }, rootConfigDir, lookupUser, lookupUID)
		if got != "/home/hugo/.xdg/avellcc" {
			t.Fatalf("got %q, want /home/hugo/.xdg/avellcc", got)
		}
	})

	t.Run("plain root falls back to root UserConfigDir", func(t *testing.T) {
		env := map[string]string{}
		got := resolveConfigDir(0, func(k string) string { return env[k] }, rootConfigDir, lookupUser, lookupUID)
		if got != "/root/.config/avellcc" {
			t.Fatalf("got %q, want /root/.config/avellcc", got)
		}
	})
}
