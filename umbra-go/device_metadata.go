package umbra

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	windowsDeviceFingerprintDomain = "umbra-device-fingerprint:v1\x00windows\x00"
	linuxDeviceFingerprintDomain   = "umbra-device-fingerprint:v1\x00linux\x00"
	darwinDeviceFingerprintDomain  = "umbra-device-fingerprint:v1\x00darwin\x00"
)

// DeviceMetadataOptions configures automatic device metadata detection.
// InstallIDPath is optional; when set, the SDK loads or creates a stable random
// install_id at that path.
type DeviceMetadataOptions struct {
	AppVersion    string
	InstallID     string
	InstallIDPath string
	Metadata      map[string]any
}

// WindowsDeviceMetadataOptions configures Windows device metadata detection.
type WindowsDeviceMetadataOptions struct {
	AppVersion    string
	InstallID     string
	InstallIDPath string
	Metadata      map[string]any
}

// LinuxDeviceMetadataOptions configures Linux device metadata detection.
type LinuxDeviceMetadataOptions struct {
	AppVersion    string
	InstallID     string
	InstallIDPath string
	Metadata      map[string]any
}

// MacOSDeviceMetadataOptions configures macOS device metadata detection.
type MacOSDeviceMetadataOptions struct {
	AppVersion    string
	InstallID     string
	InstallIDPath string
	Metadata      map[string]any
}

type linuxDeviceMetadataSource struct {
	hostname      string
	arch          string
	machineID     string
	kernelRelease string
	osRelease     map[string]string
	installID     string
}

type macOSDeviceMetadataSource struct {
	hostname       string
	arch           string
	platformUUID   string
	productName    string
	productVersion string
	buildVersion   string
	model          string
	installID      string
}

// DetectDeviceMetadata collects device metadata for the current operating
// system. Windows, Linux, and macOS are supported.
func DetectDeviceMetadata(options DeviceMetadataOptions) (DeviceMetadata, error) {
	switch runtime.GOOS {
	case "windows":
		return DetectWindowsDeviceMetadata(WindowsDeviceMetadataOptions(options))
	case "linux":
		return DetectLinuxDeviceMetadata(LinuxDeviceMetadataOptions(options))
	case "darwin":
		return DetectMacOSDeviceMetadata(MacOSDeviceMetadataOptions(options))
	default:
		return DeviceMetadata{}, invalidInput("device metadata detection is only supported on windows, linux, and macos")
	}
}

func loadOrCreateInstallID(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err == nil {
		if id := strings.TrimSpace(string(data)); id != "" {
			return id, nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	id, err := newInstallID()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil && filepath.Dir(path) != "." {
		return "", err
	}
	if err := os.WriteFile(path, []byte(id+"\n"), 0o600); err != nil {
		return "", err
	}
	return id, nil
}

func newInstallID() (string, error) {
	buf := make([]byte, 18)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func windowsDeviceFingerprint(machineGUID string) string {
	normalized := strings.ToLower(strings.TrimSpace(strings.Trim(strings.TrimSpace(machineGUID), "{}")))
	if normalized == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(windowsDeviceFingerprintDomain + normalized))
	return "windows:v1:" + hex.EncodeToString(sum[:])
}

func linuxDeviceFingerprint(machineID string) string {
	normalized := strings.ToLower(strings.TrimSpace(machineID))
	if len(normalized) != 32 {
		return ""
	}
	if _, err := hex.DecodeString(normalized); err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(linuxDeviceFingerprintDomain + normalized))
	return "linux:v1:" + hex.EncodeToString(sum[:])
}

func darwinDeviceFingerprint(platformUUID string) string {
	compact := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(strings.Trim(strings.TrimSpace(platformUUID), "{}"))), "-", "")
	if len(compact) != 32 {
		return ""
	}
	if _, err := hex.DecodeString(compact); err != nil {
		return ""
	}
	normalized := compact[:8] + "-" + compact[8:12] + "-" + compact[12:16] + "-" + compact[16:20] + "-" + compact[20:]
	sum := sha256.Sum256([]byte(darwinDeviceFingerprintDomain + normalized))
	return "darwin:v1:" + hex.EncodeToString(sum[:])
}

func buildMacOSDeviceMetadata(source macOSDeviceMetadataSource, options MacOSDeviceMetadataOptions) (DeviceMetadata, error) {
	fingerprint := darwinDeviceFingerprint(source.platformUUID)
	if fingerprint == "" {
		return DeviceMetadata{}, invalidInput("macos IOPlatformUUID is unavailable or invalid")
	}
	metadata := cloneMetadata(options.Metadata)
	if installID := strings.TrimSpace(options.InstallID); installID != "" {
		metadata["install_id"] = installID
	} else if installID := strings.TrimSpace(source.installID); installID != "" {
		metadata["install_id"] = installID
	}
	metadata["macos"] = map[string]any{
		"product_name":    strings.TrimSpace(source.productName),
		"product_version": strings.TrimSpace(source.productVersion),
		"build_version":   strings.TrimSpace(source.buildVersion),
		"model":           strings.TrimSpace(source.model),
	}

	return DeviceMetadata{
		Name:          strings.TrimSpace(source.hostname),
		Platform:      "darwin-" + normalizeMacOSArch(source.arch),
		OSVersion:     macOSVersion(source.productName, source.productVersion, source.buildVersion),
		AppVersion:    strings.TrimSpace(options.AppVersion),
		Fingerprint:   fingerprint,
		Metadata:      metadata,
		autoCollected: true,
	}, nil
}

func macOSVersion(productName, productVersion, buildVersion string) string {
	productName = strings.TrimSpace(productName)
	if productName == "" {
		productName = "macOS"
	}
	version := productName
	if productVersion = strings.TrimSpace(productVersion); productVersion != "" {
		version += " " + productVersion
	}
	if buildVersion = strings.TrimSpace(buildVersion); buildVersion != "" {
		version += " build " + buildVersion
	}
	return version
}

func normalizeMacOSArch(arch string) string {
	switch strings.ToLower(strings.TrimSpace(arch)) {
	case "x86_64", "x64", "amd64":
		return "amd64"
	case "aarch64", "arm64":
		return "arm64"
	default:
		return strings.ToLower(strings.TrimSpace(arch))
	}
}

func buildLinuxDeviceMetadata(source linuxDeviceMetadataSource, options LinuxDeviceMetadataOptions) (DeviceMetadata, error) {
	fingerprint := linuxDeviceFingerprint(source.machineID)
	if fingerprint == "" {
		return DeviceMetadata{}, invalidInput("linux machine-id is unavailable or invalid")
	}
	metadata := cloneMetadata(options.Metadata)
	if installID := strings.TrimSpace(options.InstallID); installID != "" {
		metadata["install_id"] = installID
	} else if installID := strings.TrimSpace(source.installID); installID != "" {
		metadata["install_id"] = installID
	}
	metadata["linux"] = map[string]any{
		"id":             strings.TrimSpace(source.osRelease["ID"]),
		"name":           strings.TrimSpace(source.osRelease["NAME"]),
		"version_id":     strings.TrimSpace(source.osRelease["VERSION_ID"]),
		"pretty_name":    strings.TrimSpace(source.osRelease["PRETTY_NAME"]),
		"kernel_release": strings.TrimSpace(source.kernelRelease),
	}

	return DeviceMetadata{
		Name:          strings.TrimSpace(source.hostname),
		Platform:      "linux-" + normalizeLinuxArch(source.arch),
		OSVersion:     linuxOSVersion(source.osRelease),
		AppVersion:    strings.TrimSpace(options.AppVersion),
		Fingerprint:   fingerprint,
		Metadata:      metadata,
		autoCollected: true,
	}, nil
}

func parseOSRelease(data string) map[string]string {
	values := make(map[string]string)
	for _, rawLine := range strings.Split(data, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'' {
			value = value[1 : len(value)-1]
		} else if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
			value = strings.NewReplacer(
				`\$`, `$`,
				`\"`, `"`,
				"\\`", "`",
				`\\`, `\`,
			).Replace(value[1 : len(value)-1])
		}
		values[key] = value
	}
	return values
}

func linuxOSVersion(values map[string]string) string {
	if prettyName := strings.TrimSpace(values["PRETTY_NAME"]); prettyName != "" {
		return prettyName
	}
	name := strings.TrimSpace(values["NAME"])
	if name == "" {
		name = "Linux"
	}
	if version := strings.TrimSpace(values["VERSION"]); version != "" {
		return name + " " + version
	}
	if versionID := strings.TrimSpace(values["VERSION_ID"]); versionID != "" {
		return name + " " + versionID
	}
	return name
}

func normalizeLinuxArch(arch string) string {
	switch strings.ToLower(strings.TrimSpace(arch)) {
	case "x86_64", "x64", "amd64":
		return "amd64"
	case "x86", "i386", "i686", "ia32", "386":
		return "386"
	case "aarch64", "arm64":
		return "arm64"
	default:
		return strings.ToLower(strings.TrimSpace(arch))
	}
}

func cloneMetadata(in map[string]any) map[string]any {
	out := make(map[string]any, len(in)+3)
	for key, value := range in {
		key = strings.TrimSpace(key)
		if key != "" {
			out[key] = value
		}
	}
	return out
}
