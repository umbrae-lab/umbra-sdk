//go:build linux

package umbra

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectDeviceMetadata(t *testing.T) {
	metadata, err := DetectDeviceMetadata(DeviceMetadataOptions{
		AppVersion:    "test",
		InstallIDPath: filepath.Join(t.TempDir(), "install_id"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Name == "" || !strings.HasPrefix(metadata.Platform, "linux-") {
		t.Fatalf("unexpected linux identity: %#v", metadata)
	}
	if !strings.HasPrefix(metadata.Fingerprint, "linux:v1:") || !metadata.autoCollected {
		t.Fatalf("unexpected linux fingerprint: %#v", metadata)
	}
	if metadata.Metadata["install_id"] == "" || metadata.Metadata["linux"] == nil {
		t.Fatalf("unexpected linux details: %#v", metadata.Metadata)
	}
}
