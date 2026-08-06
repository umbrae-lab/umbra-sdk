package umbra

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsDeviceFingerprintIsStable(t *testing.T) {
	const want = "windows:v1:068442b331fed45178be4b7e7a403f261b19e55ff789340babc97e60cdcb414f"
	for _, machineGUID := range []string{
		"4C4C4544-0038-3710-8051-CAC04F4B4332",
		" {4c4c4544-0038-3710-8051-cac04f4b4332} ",
	} {
		if got := windowsDeviceFingerprint(machineGUID); got != want {
			t.Fatalf("windowsDeviceFingerprint(%q) = %q, want %q", machineGUID, got, want)
		}
	}
}

func TestBuildLinuxDeviceMetadata(t *testing.T) {
	metadata, err := buildLinuxDeviceMetadata(linuxDeviceMetadataSource{
		hostname:      "luna-box",
		arch:          "x86_64",
		machineID:     "0123456789ABCDEF0123456789ABCDEF",
		kernelRelease: "6.8.0-40-generic",
		installID:     "install-123",
		osRelease: map[string]string{
			"ID":          "ubuntu",
			"NAME":        "Ubuntu",
			"VERSION_ID":  "24.04",
			"PRETTY_NAME": "Ubuntu 24.04 LTS",
		},
	}, LinuxDeviceMetadataOptions{AppVersion: "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Name != "luna-box" || metadata.Platform != "linux-amd64" || metadata.OSVersion != "Ubuntu 24.04 LTS" {
		t.Fatalf("unexpected linux metadata: %#v", metadata)
	}
	if metadata.AppVersion != "1.0.0" || metadata.Fingerprint == "" || !metadata.autoCollected {
		t.Fatalf("incomplete linux metadata: %#v", metadata)
	}
	if metadata.Metadata["install_id"] != "install-123" {
		t.Fatalf("install_id = %#v", metadata.Metadata["install_id"])
	}
}

func TestLinuxDeviceFingerprintIsStable(t *testing.T) {
	first := linuxDeviceFingerprint("0123456789ABCDEF0123456789ABCDEF")
	second := linuxDeviceFingerprint(" 0123456789abcdef0123456789abcdef\n")
	const want = "linux:v1:92dffd64dfaca130a07f2c8e1d0fa58ccb01e6d9d26bbc40ab67ac3f8f12883a"
	if first != want || second != first || !strings.HasPrefix(first, "linux:v1:") {
		t.Fatalf("linux fingerprints differ: %q != %q", first, second)
	}
}

func TestLinuxDeviceFingerprintRejectsInvalidMachineID(t *testing.T) {
	for _, machineID := range []string{"", "uninitialized", "not-a-machine-id", strings.Repeat("g", 32)} {
		if got := linuxDeviceFingerprint(machineID); got != "" {
			t.Fatalf("linuxDeviceFingerprint(%q) = %q", machineID, got)
		}
	}
}

func TestBuildMacOSDeviceMetadata(t *testing.T) {
	metadata, err := buildMacOSDeviceMetadata(macOSDeviceMetadataSource{
		hostname:       "LunaBook",
		arch:           "aarch64",
		platformUUID:   "A5C090AA-D5D6-5D65-A2CF-FA679D28A69D",
		productName:    "macOS",
		productVersion: "15.0",
		buildVersion:   "24A335",
		model:          "Mac14,2",
		installID:      "install-123",
	}, MacOSDeviceMetadataOptions{AppVersion: "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Name != "LunaBook" || metadata.Platform != "darwin-arm64" || metadata.OSVersion != "macOS 15.0 build 24A335" {
		t.Fatalf("unexpected macos metadata: %#v", metadata)
	}
	if metadata.AppVersion != "1.0.0" || !strings.HasPrefix(metadata.Fingerprint, "darwin:v1:") || !metadata.autoCollected {
		t.Fatalf("incomplete macos metadata: %#v", metadata)
	}
	if metadata.Metadata["install_id"] != "install-123" {
		t.Fatalf("install_id = %#v", metadata.Metadata["install_id"])
	}
}

func TestDarwinDeviceFingerprintIsStable(t *testing.T) {
	first := darwinDeviceFingerprint("A5C090AA-D5D6-5D65-A2CF-FA679D28A69D")
	second := darwinDeviceFingerprint(" {a5c090aa-d5d6-5d65-a2cf-fa679d28a69d} ")
	const want = "darwin:v1:afac6b0209e293a69c46159de16c305babb697bf3365628f1f5895909f57b683"
	if first != want || second != first {
		t.Fatalf("darwin fingerprints differ: %q != %q", first, second)
	}
}

func TestDarwinDeviceFingerprintRejectsInvalidPlatformUUID(t *testing.T) {
	for _, platformUUID := range []string{"", "not-a-uuid", strings.Repeat("g", 32)} {
		if got := darwinDeviceFingerprint(platformUUID); got != "" {
			t.Fatalf("darwinDeviceFingerprint(%q) = %q", platformUUID, got)
		}
	}
}

func TestParseOSRelease(t *testing.T) {
	values := parseOSRelease("# comment\nID=ubuntu\nNAME='Ubuntu'\nPRETTY_NAME=\"Ubuntu 24.04 LTS\"\n")
	if values["ID"] != "ubuntu" || values["NAME"] != "Ubuntu" || values["PRETTY_NAME"] != "Ubuntu 24.04 LTS" {
		t.Fatalf("parseOSRelease() = %#v", values)
	}
}

func TestLoadOrCreateInstallIDPersistsStableValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "install_id")
	first, err := loadOrCreateInstallID(path)
	if err != nil {
		t.Fatalf("loadOrCreateInstallID() error = %v", err)
	}
	if first == "" {
		t.Fatal("install id is empty")
	}
	second, err := loadOrCreateInstallID(path)
	if err != nil {
		t.Fatalf("loadOrCreateInstallID() second error = %v", err)
	}
	if second != first {
		t.Fatalf("install id changed: %q != %q", second, first)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != first+"\n" {
		t.Fatalf("stored install id = %q", string(data))
	}
}
