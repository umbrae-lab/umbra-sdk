//go:build !linux

package umbra

// DetectLinuxDeviceMetadata is only available on Linux.
func DetectLinuxDeviceMetadata(LinuxDeviceMetadataOptions) (DeviceMetadata, error) {
	return DeviceMetadata{}, invalidInput("linux device metadata detection is only supported on linux")
}
