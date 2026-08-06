//go:build !windows && !linux && !darwin

package umbra

func detectDeviceMetadata(DeviceMetadataOptions) (DeviceMetadata, error) {
	return DeviceMetadata{}, invalidInput("device metadata detection is only supported on windows, linux, and macos")
}
