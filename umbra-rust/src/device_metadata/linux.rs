use std::path::Path;

use crate::{
    device_metadata::{
        load_or_create_linux_install_id, parse_os_release, LinuxDeviceMetadataOptions,
        LinuxDeviceMetadataSource,
    },
    UmbraError,
};

pub(super) fn detect_source(
    options: &LinuxDeviceMetadataOptions,
) -> Result<LinuxDeviceMetadataSource, UmbraError> {
    let install_id = if let Some(install_id) = options
        .install_id
        .as_deref()
        .map(str::trim)
        .filter(|id| !id.is_empty())
    {
        Some(install_id.to_owned())
    } else if let Some(path) = options.install_id_path.as_deref() {
        Some(load_or_create_linux_install_id(path)?)
    } else {
        None
    };
    let machine_id = read_first_nonempty_file(&["/etc/machine-id", "/var/lib/dbus/machine-id"])
        .ok_or_else(|| UmbraError::invalid_input("linux machine-id is unavailable or invalid"))?;
    let os_release = read_first_nonempty_file(&["/etc/os-release", "/usr/lib/os-release"])
        .map(|value| parse_os_release(&value))
        .unwrap_or_default();
    let hostname = std::fs::read_to_string("/etc/hostname")
        .unwrap_or_else(|_| std::env::var("HOSTNAME").unwrap_or_default());
    let kernel_release = std::fs::read_to_string("/proc/sys/kernel/osrelease").unwrap_or_default();

    Ok(LinuxDeviceMetadataSource {
        hostname,
        arch: std::env::consts::ARCH.to_string(),
        os_release,
        kernel_release,
        install_id,
        machine_id: Some(machine_id),
    })
}

fn read_first_nonempty_file(paths: &[impl AsRef<Path>]) -> Option<String> {
    paths.iter().find_map(|path| {
        std::fs::read_to_string(path)
            .ok()
            .map(|value| value.trim().to_owned())
            .filter(|value| !value.is_empty())
    })
}
