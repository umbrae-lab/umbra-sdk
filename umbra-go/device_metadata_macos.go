//go:build darwin

package umbra

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// DetectMacOSDeviceMetadata collects macOS metadata suitable for device
// registration display and audit fields.
func DetectMacOSDeviceMetadata(options MacOSDeviceMetadataOptions) (DeviceMetadata, error) {
	name, _ := os.Hostname()
	platformUUID, err := readMacOSPlatformUUID()
	if err != nil || darwinDeviceFingerprint(platformUUID) == "" {
		return DeviceMetadata{}, invalidInput("macos IOPlatformUUID is unavailable or invalid")
	}
	installID := strings.TrimSpace(options.InstallID)
	if installID == "" {
		installID, err = loadOrCreateInstallID(options.InstallIDPath)
		if err != nil {
			return DeviceMetadata{}, err
		}
	}

	return buildMacOSDeviceMetadata(macOSDeviceMetadataSource{
		hostname:       name,
		arch:           runtime.GOARCH,
		platformUUID:   platformUUID,
		productName:    macOSCommandOutput("/usr/bin/sw_vers", "-productName"),
		productVersion: macOSCommandOutput("/usr/bin/sw_vers", "-productVersion"),
		buildVersion:   macOSCommandOutput("/usr/bin/sw_vers", "-buildVersion"),
		model:          macOSCommandOutput("/usr/sbin/sysctl", "-n", "hw.model"),
		installID:      installID,
	}, options)
}

func readMacOSPlatformUUID() (string, error) {
	out, err := exec.Command("/usr/sbin/ioreg", "-rd1", "-c", "IOPlatformExpertDevice", "-k", "IOPlatformUUID").Output()
	if err != nil {
		return "", err
	}
	return parseIORegStringValue(string(out), "IOPlatformUUID"), nil
}

func parseIORegStringValue(output, key string) string {
	needle := `"` + key + `"`
	for _, line := range strings.Split(output, "\n") {
		if !strings.Contains(line, needle) {
			continue
		}
		_, value, ok := strings.Cut(line, "=")
		if !ok {
			return ""
		}
		return strings.Trim(strings.TrimSpace(value), `"`)
	}
	return ""
}

func macOSCommandOutput(name string, args ...string) string {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
