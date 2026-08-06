//go:build darwin

package umbra

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectMacOSDeviceMetadata(t *testing.T) {
	metadata, err := DetectMacOSDeviceMetadata(MacOSDeviceMetadataOptions{
		AppVersion:    "test",
		InstallIDPath: filepath.Join(t.TempDir(), "install_id"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Name == "" || !strings.HasPrefix(metadata.Platform, "darwin-") {
		t.Fatalf("unexpected macos identity: %#v", metadata)
	}
	if !strings.HasPrefix(metadata.Fingerprint, "darwin:v1:") || !metadata.autoCollected {
		t.Fatalf("unexpected macos fingerprint: %#v", metadata)
	}
	if metadata.Metadata["install_id"] == "" || metadata.Metadata["macos"] == nil {
		t.Fatalf("unexpected macos details: %#v", metadata.Metadata)
	}
}

func TestParseIORegStringValue(t *testing.T) {
	output := `    "IOPlatformUUID" = "A5C090AA-D5D6-5D65-A2CF-FA679D28A69D"`
	if got := parseIORegStringValue(output, "IOPlatformUUID"); got != "A5C090AA-D5D6-5D65-A2CF-FA679D28A69D" {
		t.Fatalf("parseIORegStringValue() = %q", got)
	}
}
