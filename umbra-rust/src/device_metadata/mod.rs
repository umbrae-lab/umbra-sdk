use std::{
    collections::BTreeMap,
    path::{Path, PathBuf},
};

use base64::{engine::general_purpose::URL_SAFE_NO_PAD, Engine as _};
use rand::RngCore;
use serde_json::Value;
use sha2::{Digest, Sha256};

use crate::{device::DeviceMetadata, UmbraError};

const WINDOWS_DEVICE_FINGERPRINT_DOMAIN: &[u8] = b"umbra-device-fingerprint:v1\0windows\0";
const LINUX_DEVICE_FINGERPRINT_DOMAIN: &[u8] = b"umbra-device-fingerprint:v1\0linux\0";
const DARWIN_DEVICE_FINGERPRINT_DOMAIN: &[u8] = b"umbra-device-fingerprint:v1\0darwin\0";

#[cfg(target_os = "linux")]
mod linux;
#[cfg(target_os = "macos")]
mod macos;
#[cfg(windows)]
mod windows;

#[derive(Debug, Clone, Default)]
pub struct DeviceMetadataOptions {
    pub app_version: Option<String>,
    pub install_id: Option<String>,
    pub install_id_path: Option<PathBuf>,
    pub metadata: BTreeMap<String, Value>,
}

#[derive(Debug, Clone, Default)]
pub struct WindowsDeviceMetadataOptions {
    pub app_version: Option<String>,
    pub install_id: Option<String>,
    pub install_id_path: Option<PathBuf>,
    pub metadata: BTreeMap<String, Value>,
}

#[derive(Debug, Clone, Default)]
pub struct LinuxDeviceMetadataOptions {
    pub app_version: Option<String>,
    pub install_id: Option<String>,
    pub install_id_path: Option<PathBuf>,
    pub metadata: BTreeMap<String, Value>,
}

#[derive(Debug, Clone, Default)]
pub struct MacOSDeviceMetadataOptions {
    pub app_version: Option<String>,
    pub install_id: Option<String>,
    pub install_id_path: Option<PathBuf>,
    pub metadata: BTreeMap<String, Value>,
}

impl From<DeviceMetadataOptions> for WindowsDeviceMetadataOptions {
    fn from(options: DeviceMetadataOptions) -> Self {
        Self {
            app_version: options.app_version,
            install_id: options.install_id,
            install_id_path: options.install_id_path,
            metadata: options.metadata,
        }
    }
}

impl From<DeviceMetadataOptions> for LinuxDeviceMetadataOptions {
    fn from(options: DeviceMetadataOptions) -> Self {
        Self {
            app_version: options.app_version,
            install_id: options.install_id,
            install_id_path: options.install_id_path,
            metadata: options.metadata,
        }
    }
}

impl From<DeviceMetadataOptions> for MacOSDeviceMetadataOptions {
    fn from(options: DeviceMetadataOptions) -> Self {
        Self {
            app_version: options.app_version,
            install_id: options.install_id,
            install_id_path: options.install_id_path,
            metadata: options.metadata,
        }
    }
}

#[derive(Debug, Clone, Default)]
pub struct WindowsDeviceMetadataSource {
    pub hostname: String,
    pub arch: String,
    pub registry: BTreeMap<String, String>,
    pub install_id: Option<String>,
    pub machine_guid: Option<String>,
}

#[derive(Debug, Clone, Default)]
pub struct LinuxDeviceMetadataSource {
    pub hostname: String,
    pub arch: String,
    pub os_release: BTreeMap<String, String>,
    pub kernel_release: String,
    pub install_id: Option<String>,
    pub machine_id: Option<String>,
}

#[derive(Debug, Clone, Default)]
pub struct MacOSDeviceMetadataSource {
    pub hostname: String,
    pub arch: String,
    pub platform_uuid: Option<String>,
    pub product_name: String,
    pub product_version: String,
    pub build_version: String,
    pub model: String,
    pub install_id: Option<String>,
}

pub fn detect_device_metadata(
    options: DeviceMetadataOptions,
) -> Result<DeviceMetadata, UmbraError> {
    #[cfg(windows)]
    {
        return detect_windows_device_metadata(options.into());
    }
    #[cfg(target_os = "linux")]
    {
        return detect_linux_device_metadata(options.into());
    }
    #[cfg(target_os = "macos")]
    {
        return detect_macos_device_metadata(options.into());
    }
    #[cfg(not(any(windows, target_os = "linux", target_os = "macos")))]
    {
        let _ = options;
        Err(UmbraError::invalid_input(
            "device metadata detection is only supported on windows, linux, and macos",
        ))
    }
}

pub fn detect_windows_device_metadata(
    options: WindowsDeviceMetadataOptions,
) -> Result<DeviceMetadata, UmbraError> {
    #[cfg(windows)]
    {
        return build_windows_device_metadata(windows::detect_source(&options)?, options);
    }
    #[cfg(not(windows))]
    {
        let _ = options;
        Err(UmbraError::invalid_input(
            "windows device metadata detection is only supported on windows",
        ))
    }
}

pub fn detect_linux_device_metadata(
    options: LinuxDeviceMetadataOptions,
) -> Result<DeviceMetadata, UmbraError> {
    #[cfg(target_os = "linux")]
    {
        return build_linux_device_metadata(linux::detect_source(&options)?, options);
    }
    #[cfg(not(target_os = "linux"))]
    {
        let _ = options;
        Err(UmbraError::invalid_input(
            "linux device metadata detection is only supported on linux",
        ))
    }
}

pub fn detect_macos_device_metadata(
    options: MacOSDeviceMetadataOptions,
) -> Result<DeviceMetadata, UmbraError> {
    #[cfg(target_os = "macos")]
    {
        return build_macos_device_metadata(macos::detect_source(&options)?, options);
    }
    #[cfg(not(target_os = "macos"))]
    {
        let _ = options;
        Err(UmbraError::invalid_input(
            "macos device metadata detection is only supported on macos",
        ))
    }
}

pub fn build_windows_device_metadata(
    source: WindowsDeviceMetadataSource,
    options: WindowsDeviceMetadataOptions,
) -> Result<DeviceMetadata, UmbraError> {
    let mut metadata = options.metadata;
    let install_id = options
        .install_id
        .as_deref()
        .map(str::trim)
        .filter(|id| !id.is_empty())
        .map(str::to_owned)
        .or_else(|| {
            source
                .install_id
                .as_deref()
                .map(str::trim)
                .filter(|id| !id.is_empty())
                .map(str::to_owned)
        });
    if let Some(install_id) = install_id {
        metadata.insert("install_id".to_string(), serde_json::json!(install_id));
    }
    metadata.insert(
        "windows".to_string(),
        serde_json::json!({
            "product_name": source.registry.get("ProductName").cloned().unwrap_or_default(),
            "display_version": source.registry.get("DisplayVersion").cloned().unwrap_or_default(),
            "build": source.registry.get("CurrentBuildNumber").cloned().unwrap_or_default(),
            "ubr": source.registry.get("UBR").cloned().unwrap_or_default(),
            "edition_id": source.registry.get("EditionID").cloned().unwrap_or_default(),
        }),
    );

    let machine_guid = source
        .machine_guid
        .as_deref()
        .map(str::trim)
        .filter(|value| !value.is_empty())
        .ok_or_else(|| UmbraError::invalid_input("windows MachineGuid is unavailable"))?;
    let fingerprint = Some(windows_device_fingerprint(machine_guid));

    Ok(DeviceMetadata::auto_collected(
        source.hostname.trim().to_owned(),
        Some(format!("windows-{}", normalize_windows_arch(&source.arch))),
        Some(windows_os_version(&source.registry)),
        options
            .app_version
            .as_deref()
            .map(str::trim)
            .filter(|value| !value.is_empty())
            .map(str::to_owned),
        fingerprint,
        metadata,
    ))
}

pub fn build_linux_device_metadata(
    source: LinuxDeviceMetadataSource,
    options: LinuxDeviceMetadataOptions,
) -> Result<DeviceMetadata, UmbraError> {
    let machine_id = source
        .machine_id
        .as_deref()
        .map(str::trim)
        .filter(|value| !value.is_empty())
        .ok_or_else(|| UmbraError::invalid_input("linux machine-id is unavailable or invalid"))?;
    let fingerprint = linux_device_fingerprint(machine_id);
    if fingerprint.is_empty() {
        return Err(UmbraError::invalid_input(
            "linux machine-id is unavailable or invalid",
        ));
    }
    let mut metadata = options.metadata;
    let install_id = options
        .install_id
        .as_deref()
        .map(str::trim)
        .filter(|id| !id.is_empty())
        .map(str::to_owned)
        .or_else(|| {
            source
                .install_id
                .as_deref()
                .map(str::trim)
                .filter(|id| !id.is_empty())
                .map(str::to_owned)
        });
    if let Some(install_id) = install_id {
        metadata.insert("install_id".to_string(), serde_json::json!(install_id));
    }
    metadata.insert(
        "linux".to_string(),
        serde_json::json!({
            "id": source.os_release.get("ID").cloned().unwrap_or_default(),
            "name": source.os_release.get("NAME").cloned().unwrap_or_default(),
            "version_id": source.os_release.get("VERSION_ID").cloned().unwrap_or_default(),
            "pretty_name": source.os_release.get("PRETTY_NAME").cloned().unwrap_or_default(),
            "kernel_release": source.kernel_release.trim(),
        }),
    );

    Ok(DeviceMetadata::auto_collected(
        source.hostname.trim().to_owned(),
        Some(format!("linux-{}", normalize_linux_arch(&source.arch))),
        Some(linux_os_version(&source.os_release)),
        options
            .app_version
            .as_deref()
            .map(str::trim)
            .filter(|value| !value.is_empty())
            .map(str::to_owned),
        Some(fingerprint),
        metadata,
    ))
}

pub fn build_macos_device_metadata(
    source: MacOSDeviceMetadataSource,
    options: MacOSDeviceMetadataOptions,
) -> Result<DeviceMetadata, UmbraError> {
    let platform_uuid = source
        .platform_uuid
        .as_deref()
        .map(str::trim)
        .filter(|value| !value.is_empty())
        .ok_or_else(|| {
            UmbraError::invalid_input("macos IOPlatformUUID is unavailable or invalid")
        })?;
    let fingerprint = darwin_device_fingerprint(platform_uuid);
    if fingerprint.is_empty() {
        return Err(UmbraError::invalid_input(
            "macos IOPlatformUUID is unavailable or invalid",
        ));
    }

    let mut metadata = options.metadata;
    let install_id = options
        .install_id
        .as_deref()
        .map(str::trim)
        .filter(|id| !id.is_empty())
        .map(str::to_owned)
        .or_else(|| {
            source
                .install_id
                .as_deref()
                .map(str::trim)
                .filter(|id| !id.is_empty())
                .map(str::to_owned)
        });
    if let Some(install_id) = install_id {
        metadata.insert("install_id".to_string(), serde_json::json!(install_id));
    }
    metadata.insert(
        "macos".to_string(),
        serde_json::json!({
            "product_name": source.product_name.trim(),
            "product_version": source.product_version.trim(),
            "build_version": source.build_version.trim(),
            "model": source.model.trim(),
        }),
    );

    Ok(DeviceMetadata::auto_collected(
        source.hostname.trim().to_owned(),
        Some(format!("darwin-{}", normalize_macos_arch(&source.arch))),
        Some(macos_version(
            &source.product_name,
            &source.product_version,
            &source.build_version,
        )),
        options
            .app_version
            .as_deref()
            .map(str::trim)
            .filter(|value| !value.is_empty())
            .map(str::to_owned),
        Some(fingerprint),
        metadata,
    ))
}

pub fn load_or_create_windows_install_id(path: impl AsRef<Path>) -> Result<String, UmbraError> {
    load_or_create_install_id(path)
}

pub fn load_or_create_linux_install_id(path: impl AsRef<Path>) -> Result<String, UmbraError> {
    load_or_create_install_id(path)
}

pub fn load_or_create_macos_install_id(path: impl AsRef<Path>) -> Result<String, UmbraError> {
    load_or_create_install_id(path)
}

fn load_or_create_install_id(path: impl AsRef<Path>) -> Result<String, UmbraError> {
    let path = path.as_ref();
    match std::fs::read_to_string(path) {
        Ok(value) if !value.trim().is_empty() => return Ok(value.trim().to_owned()),
        Ok(_) => {}
        Err(err) if err.kind() == std::io::ErrorKind::NotFound => {}
        Err(err) => return Err(err.into()),
    }
    let install_id = new_install_id();
    if let Some(parent) = path.parent() {
        if !parent.as_os_str().is_empty() {
            std::fs::create_dir_all(parent)?;
        }
    }
    std::fs::write(path, format!("{install_id}\n"))?;
    Ok(install_id)
}

pub fn parse_os_release(input: &str) -> BTreeMap<String, String> {
    let mut values = BTreeMap::new();
    for line in input.lines().map(str::trim) {
        if line.is_empty() || line.starts_with('#') {
            continue;
        }
        let Some((key, raw_value)) = line.split_once('=') else {
            continue;
        };
        let key = key.trim();
        if key.is_empty() {
            continue;
        }
        let raw_value = raw_value.trim();
        let value = if raw_value.len() >= 2
            && ((raw_value.starts_with('"') && raw_value.ends_with('"'))
                || (raw_value.starts_with('\'') && raw_value.ends_with('\'')))
        {
            raw_value[1..raw_value.len() - 1]
                .replace("\\\"", "\"")
                .replace("\\\\", "\\")
        } else {
            raw_value.to_string()
        };
        values.insert(key.to_string(), value);
    }
    values
}

pub fn parse_reg_query_value(output: &str, value: &str) -> String {
    let wanted = value.to_lowercase();
    for line in output.lines().map(str::trim) {
        if !line.to_lowercase().starts_with(&wanted) {
            continue;
        }
        let fields: Vec<_> = line.split_whitespace().collect();
        if fields.len() < 3 {
            return String::new();
        }
        return fields[2..].join(" ");
    }
    String::new()
}

fn windows_os_version(values: &BTreeMap<String, String>) -> String {
    let mut version = values
        .get("ProductName")
        .map(String::as_str)
        .unwrap_or("Windows")
        .trim()
        .to_owned();
    if version.is_empty() {
        version = "Windows".to_string();
    }
    if let Some(display_version) = values.get("DisplayVersion").map(String::as_str) {
        if !display_version.trim().is_empty() {
            version.push(' ');
            version.push_str(display_version.trim());
        }
    }
    if let Some(build) = values.get("CurrentBuildNumber").map(String::as_str) {
        if !build.trim().is_empty() {
            version.push_str(" build ");
            version.push_str(build.trim());
            if let Some(ubr) = values.get("UBR").map(String::as_str) {
                if ubr.trim().parse::<u64>().is_ok() {
                    version.push('.');
                    version.push_str(ubr.trim());
                }
            }
        }
    }
    version.trim().to_owned()
}

fn normalize_windows_arch(arch: &str) -> &str {
    match arch {
        "x86_64" => "amd64",
        "x86" => "386",
        value => value,
    }
}

fn linux_os_version(values: &BTreeMap<String, String>) -> String {
    if let Some(pretty_name) = values.get("PRETTY_NAME").map(String::as_str) {
        if !pretty_name.trim().is_empty() {
            return pretty_name.trim().to_owned();
        }
    }
    let name = values
        .get("NAME")
        .map(String::as_str)
        .map(str::trim)
        .filter(|value| !value.is_empty())
        .unwrap_or("Linux");
    let version = values
        .get("VERSION")
        .or_else(|| values.get("VERSION_ID"))
        .map(String::as_str)
        .map(str::trim)
        .filter(|value| !value.is_empty());
    match version {
        Some(version) => format!("{name} {version}"),
        None => name.to_owned(),
    }
}

fn normalize_linux_arch(arch: &str) -> &str {
    match arch.trim().to_lowercase().as_str() {
        "x86_64" | "x64" | "amd64" => "amd64",
        "x86" | "i386" | "i686" | "ia32" | "386" => "386",
        "aarch64" | "arm64" => "arm64",
        _ => arch.trim(),
    }
}

fn macos_version(product_name: &str, product_version: &str, build_version: &str) -> String {
    let product_name = match product_name.trim() {
        "" => "macOS",
        value => value,
    };
    let mut version = product_name.to_owned();
    if !product_version.trim().is_empty() {
        version.push(' ');
        version.push_str(product_version.trim());
    }
    if !build_version.trim().is_empty() {
        version.push_str(" build ");
        version.push_str(build_version.trim());
    }
    version
}

fn normalize_macos_arch(arch: &str) -> &str {
    match arch.trim().to_lowercase().as_str() {
        "x86_64" | "x64" | "amd64" => "amd64",
        "aarch64" | "arm64" => "arm64",
        _ => arch.trim(),
    }
}

fn new_install_id() -> String {
    let mut bytes = [0_u8; 18];
    rand::thread_rng().fill_bytes(&mut bytes);
    URL_SAFE_NO_PAD.encode(bytes)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_reg_query_value() {
        let output = r#"
HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows NT\CurrentVersion
    ProductName    REG_SZ    Windows 11 Pro
"#;
        assert_eq!(
            parse_reg_query_value(output, "ProductName"),
            "Windows 11 Pro"
        );
    }

    #[test]
    fn builds_windows_device_metadata() {
        let mut registry = BTreeMap::new();
        registry.insert("ProductName".to_string(), "Windows 11 Pro".to_string());
        registry.insert("DisplayVersion".to_string(), "23H2".to_string());
        registry.insert("CurrentBuildNumber".to_string(), "22631".to_string());
        registry.insert("UBR".to_string(), "3593".to_string());
        registry.insert("EditionID".to_string(), "Professional".to_string());

        let metadata = build_windows_device_metadata(
            WindowsDeviceMetadataSource {
                hostname: "LunaBook".to_string(),
                arch: "x86_64".to_string(),
                registry,
                install_id: Some("install-123".to_string()),
                machine_guid: Some("machine-guid".to_string()),
            },
            WindowsDeviceMetadataOptions {
                app_version: Some("1.0.0".to_string()),
                ..Default::default()
            },
        )
        .unwrap();

        assert_eq!(metadata.name, "LunaBook");
        assert_eq!(metadata.platform.as_deref(), Some("windows-amd64"));
        assert_eq!(
            metadata.os_version.as_deref(),
            Some("Windows 11 Pro 23H2 build 22631.3593")
        );
        assert_eq!(metadata.app_version.as_deref(), Some("1.0.0"));
        assert_eq!(
            metadata.metadata.get("install_id"),
            Some(&serde_json::json!("install-123"))
        );
        assert_eq!(
            metadata.fingerprint.as_deref(),
            Some("windows:v1:dedf1fa9f8b1d3b4826b2a935b09f6fca8280863881c1989d21c86885fdecf16")
        );
    }

    #[test]
    fn requires_windows_machine_guid() {
        let err = build_windows_device_metadata(
            WindowsDeviceMetadataSource {
                hostname: "LunaBook".to_string(),
                arch: "x86_64".to_string(),
                ..Default::default()
            },
            WindowsDeviceMetadataOptions::default(),
        )
        .unwrap_err();
        assert!(err
            .to_string()
            .contains("windows MachineGuid is unavailable"));
    }

    #[test]
    fn persists_windows_install_id() {
        let dir = tempfile::tempdir().unwrap();
        let path = dir.path().join("install_id");
        let first = load_or_create_windows_install_id(&path).unwrap();
        let second = load_or_create_windows_install_id(&path).unwrap();
        assert_eq!(first, second);
        assert_eq!(std::fs::read_to_string(path).unwrap(), format!("{first}\n"));
    }

    #[test]
    fn keeps_windows_device_fingerprint_stable() {
        let first = windows_device_fingerprint("4C4C4544-0038-3710-8051-CAC04F4B4332");
        let second = windows_device_fingerprint(" {4c4c4544-0038-3710-8051-cac04f4b4332} ");
        assert_eq!(
            first,
            "windows:v1:068442b331fed45178be4b7e7a403f261b19e55ff789340babc97e60cdcb414f"
        );
        assert_eq!(second, first);
    }

    #[test]
    fn builds_linux_device_metadata() {
        let os_release = parse_os_release(
            "ID=ubuntu\nNAME='Ubuntu'\nVERSION_ID=\"24.04\"\nPRETTY_NAME=\"Ubuntu 24.04 LTS\"\n",
        );
        let metadata = build_linux_device_metadata(
            LinuxDeviceMetadataSource {
                hostname: "luna-box".to_string(),
                arch: "x86_64".to_string(),
                os_release,
                kernel_release: "6.8.0-40-generic".to_string(),
                install_id: Some("install-123".to_string()),
                machine_id: Some("0123456789ABCDEF0123456789ABCDEF".to_string()),
            },
            LinuxDeviceMetadataOptions {
                app_version: Some("1.0.0".to_string()),
                ..Default::default()
            },
        )
        .unwrap();

        assert_eq!(metadata.name, "luna-box");
        assert_eq!(metadata.platform.as_deref(), Some("linux-amd64"));
        assert_eq!(metadata.os_version.as_deref(), Some("Ubuntu 24.04 LTS"));
        assert_eq!(metadata.app_version.as_deref(), Some("1.0.0"));
        assert!(metadata
            .fingerprint
            .as_deref()
            .is_some_and(|value| value.starts_with("linux:v1:")));
        assert_eq!(
            metadata.metadata.get("install_id"),
            Some(&serde_json::json!("install-123"))
        );
    }

    #[test]
    fn keeps_linux_device_fingerprint_stable() {
        let first = linux_device_fingerprint("0123456789ABCDEF0123456789ABCDEF");
        let second = linux_device_fingerprint(" 0123456789abcdef0123456789abcdef\n");
        assert_eq!(
            first,
            "linux:v1:92dffd64dfaca130a07f2c8e1d0fa58ccb01e6d9d26bbc40ab67ac3f8f12883a"
        );
        assert_eq!(first, second);
        assert!(first.starts_with("linux:v1:"));
        assert!(linux_device_fingerprint("uninitialized").is_empty());
    }

    #[test]
    fn builds_macos_device_metadata() {
        let metadata = build_macos_device_metadata(
            MacOSDeviceMetadataSource {
                hostname: "LunaBook".to_string(),
                arch: "aarch64".to_string(),
                platform_uuid: Some("A5C090AA-D5D6-5D65-A2CF-FA679D28A69D".to_string()),
                product_name: "macOS".to_string(),
                product_version: "15.0".to_string(),
                build_version: "24A335".to_string(),
                model: "Mac14,2".to_string(),
                install_id: Some("install-123".to_string()),
            },
            MacOSDeviceMetadataOptions {
                app_version: Some("1.0.0".to_string()),
                ..Default::default()
            },
        )
        .unwrap();

        assert_eq!(metadata.name, "LunaBook");
        assert_eq!(metadata.platform.as_deref(), Some("darwin-arm64"));
        assert_eq!(
            metadata.os_version.as_deref(),
            Some("macOS 15.0 build 24A335")
        );
        assert_eq!(metadata.app_version.as_deref(), Some("1.0.0"));
        assert!(metadata
            .fingerprint
            .as_deref()
            .is_some_and(|value| value.starts_with("darwin:v1:")));
        assert_eq!(
            metadata.metadata.get("install_id"),
            Some(&serde_json::json!("install-123"))
        );
    }

    #[test]
    fn keeps_darwin_device_fingerprint_stable() {
        let first = darwin_device_fingerprint("A5C090AA-D5D6-5D65-A2CF-FA679D28A69D");
        let second = darwin_device_fingerprint(" {a5c090aa-d5d6-5d65-a2cf-fa679d28a69d} ");
        assert_eq!(
            first,
            "darwin:v1:afac6b0209e293a69c46159de16c305babb697bf3365628f1f5895909f57b683"
        );
        assert_eq!(first, second);
        assert!(first.starts_with("darwin:v1:"));
        assert!(darwin_device_fingerprint("not-a-uuid").is_empty());
    }
}

fn windows_device_fingerprint(machine_guid: &str) -> String {
    let normalized = machine_guid
        .trim()
        .trim_start_matches('{')
        .trim_end_matches('}')
        .trim()
        .to_lowercase();
    if normalized.is_empty() {
        return String::new();
    }
    let mut hasher = Sha256::new();
    hasher.update(WINDOWS_DEVICE_FINGERPRINT_DOMAIN);
    hasher.update(normalized.as_bytes());
    format!("windows:v1:{:x}", hasher.finalize())
}

fn linux_device_fingerprint(machine_id: &str) -> String {
    let normalized = machine_id.trim().to_lowercase();
    if normalized.len() != 32 || !normalized.bytes().all(|value| value.is_ascii_hexdigit()) {
        return String::new();
    }
    let mut hasher = Sha256::new();
    hasher.update(LINUX_DEVICE_FINGERPRINT_DOMAIN);
    hasher.update(normalized.as_bytes());
    format!("linux:v1:{:x}", hasher.finalize())
}

fn darwin_device_fingerprint(platform_uuid: &str) -> String {
    let compact = platform_uuid
        .trim()
        .trim_start_matches('{')
        .trim_end_matches('}')
        .trim()
        .to_lowercase()
        .replace('-', "");
    if compact.len() != 32 || !compact.bytes().all(|value| value.is_ascii_hexdigit()) {
        return String::new();
    }
    let normalized = format!(
        "{}-{}-{}-{}-{}",
        &compact[..8],
        &compact[8..12],
        &compact[12..16],
        &compact[16..20],
        &compact[20..]
    );
    let mut hasher = Sha256::new();
    hasher.update(DARWIN_DEVICE_FINGERPRINT_DOMAIN);
    hasher.update(normalized.as_bytes());
    format!("darwin:v1:{:x}", hasher.finalize())
}
