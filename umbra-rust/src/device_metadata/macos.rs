use std::process::Command;

use crate::{
    device_metadata::{
        load_or_create_macos_install_id, MacOSDeviceMetadataOptions, MacOSDeviceMetadataSource,
    },
    UmbraError,
};

pub(super) fn detect_source(
    options: &MacOSDeviceMetadataOptions,
) -> Result<MacOSDeviceMetadataSource, UmbraError> {
    let install_id = if let Some(install_id) = options
        .install_id
        .as_deref()
        .map(str::trim)
        .filter(|id| !id.is_empty())
    {
        Some(install_id.to_owned())
    } else if let Some(path) = options.install_id_path.as_deref() {
        Some(load_or_create_macos_install_id(path)?)
    } else {
        None
    };

    let ioreg = command_output(
        "/usr/sbin/ioreg",
        &[
            "-rd1",
            "-c",
            "IOPlatformExpertDevice",
            "-k",
            "IOPlatformUUID",
        ],
    );
    let platform_uuid = parse_ioreg_string_value(&ioreg, "IOPlatformUUID");
    if platform_uuid.is_empty() {
        return Err(UmbraError::invalid_input(
            "macos IOPlatformUUID is unavailable or invalid",
        ));
    }

    Ok(MacOSDeviceMetadataSource {
        hostname: command_output("/bin/hostname", &[]),
        arch: std::env::consts::ARCH.to_string(),
        platform_uuid: Some(platform_uuid),
        product_name: command_output("/usr/bin/sw_vers", &["-productName"]),
        product_version: command_output("/usr/bin/sw_vers", &["-productVersion"]),
        build_version: command_output("/usr/bin/sw_vers", &["-buildVersion"]),
        model: command_output("/usr/sbin/sysctl", &["-n", "hw.model"]),
        install_id,
    })
}

fn command_output(command: &str, args: &[&str]) -> String {
    Command::new(command)
        .args(args)
        .output()
        .ok()
        .filter(|output| output.status.success())
        .map(|output| String::from_utf8_lossy(&output.stdout).trim().to_owned())
        .unwrap_or_default()
}

fn parse_ioreg_string_value(output: &str, key: &str) -> String {
    let needle = format!("\"{key}\"");
    output
        .lines()
        .find(|line| line.contains(&needle))
        .and_then(|line| line.split_once('='))
        .map(|(_, value)| value.trim().trim_matches('"').to_owned())
        .unwrap_or_default()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_ioreg_string_value() {
        let output = r#"    "IOPlatformUUID" = "A5C090AA-D5D6-5D65-A2CF-FA679D28A69D""#;
        assert_eq!(
            parse_ioreg_string_value(output, "IOPlatformUUID"),
            "A5C090AA-D5D6-5D65-A2CF-FA679D28A69D"
        );
    }
}
