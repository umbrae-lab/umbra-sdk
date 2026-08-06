//go:build linux

package umbra

import (
	"errors"
	"os"
	"runtime"
	"strings"
)

var linuxMachineIDPaths = []string{"/etc/machine-id", "/var/lib/dbus/machine-id"}

var linuxOSReleasePaths = []string{"/etc/os-release", "/usr/lib/os-release"}

// DetectLinuxDeviceMetadata collects Linux metadata suitable for device
// registration display and audit fields.
func DetectLinuxDeviceMetadata(options LinuxDeviceMetadataOptions) (DeviceMetadata, error) {
	name, _ := os.Hostname()
	machineID, err := readFirstNonemptyLinuxFile(linuxMachineIDPaths)
	if err != nil || machineID == "" {
		return DeviceMetadata{}, invalidInput("linux machine-id is unavailable or invalid")
	}
	osReleaseData, _ := readFirstNonemptyLinuxFile(linuxOSReleasePaths)
	kernelRelease, _ := os.ReadFile("/proc/sys/kernel/osrelease")

	installID := strings.TrimSpace(options.InstallID)
	if installID == "" {
		installID, err = loadOrCreateInstallID(options.InstallIDPath)
		if err != nil {
			return DeviceMetadata{}, err
		}
	}
	return buildLinuxDeviceMetadata(linuxDeviceMetadataSource{
		hostname:      name,
		arch:          runtime.GOARCH,
		machineID:     machineID,
		kernelRelease: string(kernelRelease),
		osRelease:     parseOSRelease(osReleaseData),
		installID:     installID,
	}, options)
}

func readFirstNonemptyLinuxFile(paths []string) (string, error) {
	var lastErr error
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				lastErr = err
			}
			continue
		}
		if value := strings.TrimSpace(string(data)); value != "" {
			return value, nil
		}
	}
	return "", lastErr
}
