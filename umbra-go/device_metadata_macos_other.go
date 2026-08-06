//go:build !darwin

package umbra

// DetectMacOSDeviceMetadata is only available on macOS.
func DetectMacOSDeviceMetadata(MacOSDeviceMetadataOptions) (DeviceMetadata, error) {
	return DeviceMetadata{}, invalidInput("macos device metadata detection is only supported on macos")
}
