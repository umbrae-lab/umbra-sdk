use serde::{Deserialize, Serialize};
use std::collections::BTreeMap;
type Localized = BTreeMap<String, String>;

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct MarketCategory {
    pub key: String,
    pub label: String,
    pub icon: String,
    pub enabled: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct MarketBanner {
    pub image_url: String,
    pub link_url: Option<String>,
    pub alt: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct PublicPlugin {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub platforms: Option<Vec<MarketPlatform>>,
    pub author_avatar_url: Option<String>,
    pub id: String,
    pub market: String,
    #[serde(default, deserialize_with = "nullable_map")]
    pub name: Localized,
    #[serde(default, deserialize_with = "nullable_map")]
    pub description: Localized,
    pub author: String,
    pub icon_url: String,
    pub homepage: String,
    pub repository: String,
    pub license: String,
    pub keywords: Vec<String>,
    pub categories: Vec<String>,
    pub installs: u64,
    pub latest_version: String,
    pub updated_at: String,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum MarketPlatform {
    DarwinAmd64,
    DarwinArm64,
    LinuxAmd64,
    LinuxArm64,
    WindowsAmd64,
    WindowsArm64,
    #[serde(other)]
    Unknown,
}

impl MarketPlatform {
    pub fn current() -> Option<Self> {
        use std::env::consts::{ARCH, OS};
        match (OS, ARCH) {
            ("macos", "aarch64") => Some(Self::DarwinArm64),
            ("macos", "x86_64") => Some(Self::DarwinAmd64),
            ("linux", "aarch64") => Some(Self::LinuxArm64),
            ("linux", "x86_64") => Some(Self::LinuxAmd64),
            ("windows", "aarch64") => Some(Self::WindowsArm64),
            ("windows", "x86_64") => Some(Self::WindowsAmd64),
            _ => None,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct MarketVersion {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub platforms: Option<Vec<MarketPlatform>>,
    pub version: String,
    pub api_version: u32,
    #[serde(default, deserialize_with = "nullable_map")]
    pub engines: Localized,
    pub url: String,
    pub sha256: String,
    pub size: u64,
    pub changelog: Option<String>,
    pub published_at: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct PublicPluginDetail {
    #[serde(flatten)]
    pub summary: PublicPlugin,
    pub versions: Vec<MarketVersion>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct PluginPage {
    pub items: Vec<PublicPlugin>,
    pub total: i64,
    pub page: u32,
    pub page_size: u32,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct CollectionPluginPreview {
    pub plugin_key: String,
    #[serde(default, deserialize_with = "nullable_map")]
    pub name: Localized,
    pub icon_url: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct CollectionPluginItem {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub platforms: Option<Vec<MarketPlatform>>,
    pub plugin_id: u64,
    pub plugin_key: String,
    #[serde(default, deserialize_with = "nullable_map")]
    pub name: Localized,
    #[serde(default, deserialize_with = "nullable_map")]
    pub description: Localized,
    pub author: String,
    pub icon_url: String,
    pub categories: Vec<String>,
    pub installs: u64,
    pub latest_version: String,
    pub download_url: String,
    pub status: String,
    pub available: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct PublicCollection {
    pub icon_url: Option<String>,
    pub author_avatar_url: Option<String>,
    pub id: String,
    pub market: String,
    pub name: String,
    pub description: String,
    pub author: String,
    pub plugin_count: u32,
    pub available_plugin_count: u32,
    pub downloads: u64,
    pub preview_plugins: Vec<CollectionPluginPreview>,
    pub updated_at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct PublicCollectionDetail {
    #[serde(flatten)]
    pub summary: PublicCollection,
    pub plugins: Vec<CollectionPluginItem>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct CollectionPage {
    pub items: Vec<PublicCollection>,
    pub total: i64,
    pub page: u32,
    pub page_size: u32,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IndexPlugin {
    pub id: String,
    #[serde(default, deserialize_with = "nullable_map")]
    pub name: Localized,
    #[serde(default, deserialize_with = "nullable_map")]
    pub description: Localized,
    pub author: String,
    pub icon: String,
    pub homepage: String,
    pub repository: String,
    pub license: String,
    pub keywords: Vec<String>,
    pub categories: Vec<String>,
    pub installs: u64,
    pub updated_at: String,
    pub versions: Vec<MarketVersion>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IndexCollection {
    pub icon: Option<String>,
    pub id: String,
    pub name: String,
    pub description: String,
    pub author: String,
    pub plugins: Vec<String>,
    pub downloads: u64,
    pub updated_at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct MarketIndex {
    pub schema: u32,
    pub tenant: String,
    pub revision: u64,
    pub generated_at: String,
    pub plugins: Vec<IndexPlugin>,
    pub collections: Vec<IndexCollection>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct MarketRevocation {
    pub id: String,
    pub versions: Vec<String>,
    pub action: String,
    pub reason: String,
    pub revoked_at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct MarketRevocations {
    pub schema: u32,
    pub tenant: String,
    pub revision: u64,
    pub generated_at: String,
    pub items: Vec<MarketRevocation>,
}

// A missing optional manifest field can be stored as JSON null.
fn nullable_map<'de, D: serde::Deserializer<'de>>(d: D) -> Result<Localized, D::Error> {
    Ok(Option::<Localized>::deserialize(d)?.unwrap_or_default())
}
