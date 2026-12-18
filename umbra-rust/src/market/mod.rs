//! Anonymous, tenant-scoped catalog and distribution client.
mod resolve;
mod types;
pub use resolve::{MarketHost, MarketUpdate, ResolvedVersion};
pub use types::*;

use crate::{api::decode_envelope, UmbraError};
use bytes::Bytes;
use regex::Regex;
use reqwest::{header::HeaderMap, Client, Response, StatusCode, Url};
use resolve::Version;
use serde::{de::DeserializeOwned, Deserialize};
use sha2::{Digest, Sha256};
use std::{
    collections::BTreeMap,
    sync::{Arc, LazyLock, Mutex},
    time::Duration,
};

type Result<T> = std::result::Result<T, UmbraError>;
use UmbraError::InvalidInput;
static KEY: LazyLock<Regex> = LazyLock::new(|| Regex::new("^[a-z][a-z0-9-]{0,63}$").unwrap());

#[derive(Debug, Default, Clone)]
pub struct MarketConfig {
    /// Public application identifier used for anonymous usage statistics.
    pub client_id: String,
    pub client_version: Option<String>,
    pub base_url: String,
    /// Uses base_url when omitted.
    pub cdn_url: Option<String>,
    pub market: String,
    pub user_agent: Option<String>,
}

#[derive(Debug, Default, Clone)]
pub struct MarketQuery {
    pub q: String,
    pub sort: String,
    pub category: String,
    pub page: u32,
    pub page_size: u32,
}

impl MarketQuery {
    fn params(&self, plugins: bool) -> Vec<(&str, String)> {
        let mut out = Vec::new();
        if !self.q.is_empty() {
            out.push(("q", self.q.clone()))
        }
        if !self.sort.is_empty() {
            out.push(("sort", self.sort.clone()))
        }
        if plugins && !self.category.is_empty() {
            out.push(("category", self.category.clone()))
        }
        if self.page > 0 {
            out.push(("page", self.page.to_string()))
        }
        if self.page_size > 0 {
            out.push(("page_size", self.page_size.to_string()))
        }
        out
    }
}

#[derive(Deserialize)]
struct Items<T> {
    items: Vec<T>,
}

#[derive(Clone)]
struct Cached {
    etag: String,
    raw: Bytes,
}

#[derive(Clone)]
pub struct MarketClient {
    api_headers: HeaderMap,
    api: String,
    cdn: String,
    market: String,
    http: Client,
    cache: Arc<Mutex<BTreeMap<&'static str, Cached>>>,
}

fn base_url(raw: &str) -> Result<String> {
    let url = Url::parse(raw).map_err(|_| InvalidInput("invalid market URL".into()))?;
    let local = url.scheme() == "http"
        && matches!(url.host_str(), Some("localhost" | "127.0.0.1" | "[::1]"));
    if (!local && url.scheme() != "https")
        || !url.username().is_empty()
        || url.password().is_some()
        || url.query().is_some()
        || url.fragment().is_some()
    {
        return Err(InvalidInput("invalid market URL".into()));
    }
    Ok(url.as_str().trim_end_matches('/').to_owned())
}

fn key(id: &str) -> Result<&str> {
    if !KEY.is_match(id) {
        return Err(InvalidInput("invalid market item key".into()));
    }
    Ok(id)
}

async fn read_bytes(mut res: Response, limit: u64) -> Result<Vec<u8>> {
    if res.status() != StatusCode::OK {
        if !res.status().is_success() {
            decode_envelope::<serde_json::Value>(res).await?;
        }
        return Err(InvalidInput("unexpected download status".into()));
    }
    if res.content_length().is_some_and(|n| n > limit) {
        return Err(InvalidInput("market response exceeds size limit".into()));
    }
    let mut buf = Vec::new();
    while let Some(part) = res.chunk().await? {
        if (buf.len() + part.len()) as u64 > limit {
            return Err(InvalidInput("market response exceeds size limit".into()));
        }
        buf.extend_from_slice(&part)
    }
    Ok(buf)
}

impl MarketClient {
    pub fn new(cfg: MarketConfig) -> Result<Self> {
        let market = cfg.market;
        if !Regex::new("^[a-z0-9][a-z0-9_-]{1,62}[a-z0-9]$")
            .unwrap()
            .is_match(&market)
            || matches!(market.as_str(), "author" | "dev")
        {
            return Err(InvalidInput("invalid market key".into()));
        }
        if !Regex::new("^[A-Za-z0-9._:+-]{1,128}$")
            .unwrap()
            .is_match(&cfg.client_id)
        {
            return Err(InvalidInput("invalid market client ID".into()));
        }
        let mut api_headers = HeaderMap::new();
        api_headers.insert("x-umbra-client-id", cfg.client_id.parse().unwrap());
        if let Some(version) = cfg.client_version {
            if !Regex::new("^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$")
                .unwrap()
                .is_match(&version)
            {
                return Err(InvalidInput("invalid market client version".into()));
            }
            api_headers.insert("x-umbra-client-version", version.parse().unwrap());
        }
        api_headers.insert("x-umbra-sdk", "umbra-rust".parse().unwrap());
        api_headers.insert(
            "x-umbra-sdk-version",
            env!("CARGO_PKG_VERSION").parse().unwrap(),
        );
        let api = format!("{}/api/v1/market/{market}", base_url(&cfg.base_url)?);
        let cdn = base_url(cfg.cdn_url.as_deref().unwrap_or(&cfg.base_url))?;
        let http = Client::builder()
            .timeout(Duration::from_secs(120))
            .redirect(reqwest::redirect::Policy::none())
            .user_agent(cfg.user_agent.as_deref().unwrap_or("umbra-rust"))
            .build()?;
        Ok(Self {
            api_headers,
            api,
            cdn,
            market,
            http,
            cache: Default::default(),
        })
    }

    async fn get<T: DeserializeOwned>(&self, path: &str, query: &[(&str, String)]) -> Result<T> {
        let response = self
            .http
            .get(format!("{}/{path}", self.api))
            .headers(self.api_headers.clone())
            .query(query)
            .send()
            .await?;
        decode_envelope(response).await
    }

    pub async fn categories(&self) -> Result<Vec<MarketCategory>> {
        Ok(self
            .get::<Items<MarketCategory>>("categories", &[])
            .await?
            .items)
    }

    pub async fn banners(&self) -> Result<Vec<MarketBanner>> {
        Ok(self.get::<Items<MarketBanner>>("banners", &[]).await?.items)
    }

    pub async fn list_plugins(&self, q: &MarketQuery) -> Result<PluginPage> {
        let page: PluginPage = self.get("plugins", &q.params(true)).await?;
        if page.items.iter().any(|p| p.market != self.market) {
            return Err(InvalidInput("plugin market mismatch".into()));
        }
        Ok(page)
    }

    pub async fn get_plugin(&self, id: &str) -> Result<PublicPluginDetail> {
        let p: PublicPluginDetail = self.get(&format!("plugins/{}", key(id)?), &[]).await?;
        if p.summary.market != self.market || p.summary.id != id {
            return Err(InvalidInput("plugin identity mismatch".into()));
        }
        Ok(p)
    }

    pub async fn list_collections(&self, q: &MarketQuery) -> Result<CollectionPage> {
        let page: CollectionPage = self.get("collections", &q.params(false)).await?;
        if page.items.iter().any(|p| p.market != self.market) {
            return Err(InvalidInput("collection market mismatch".into()));
        }
        Ok(page)
    }

    pub async fn get_collection(&self, id: &str) -> Result<PublicCollectionDetail> {
        let p: PublicCollectionDetail = self.get(&format!("collections/{}", key(id)?), &[]).await?;
        if p.summary.market != self.market || p.summary.id != id {
            return Err(InvalidInput("collection identity mismatch".into()));
        }
        Ok(p)
    }

    pub async fn record_install(
        &self,
        id: &str,
        version: &str,
        installation_id: &str,
    ) -> Result<bool> {
        #[derive(Deserialize)]
        struct Install {
            counted: bool,
        }
        let res = self
            .http
            .post(format!("{}/plugins/{}/installs", self.api, key(id)?))
            .headers(self.api_headers.clone())
            .json(&serde_json::json!({"version":version,"installation_id":installation_id}))
            .send()
            .await?;
        Ok(decode_envelope::<Install>(res).await?.counted)
    }
    async fn document<T: DeserializeOwned>(
        &self,
        name: &'static str,
        valid: impl FnOnce(&T) -> bool,
    ) -> Result<T> {
        let old = self.cache.lock().unwrap().get(name).cloned();
        let mut req = self.http.get(format!(
            "{}/market/{}/v1/{name}.json",
            self.cdn, self.market
        ));
        if let Some(entry) = &old {
            req = req.header("If-None-Match", &entry.etag)
        }
        let response = req.send().await?;
        if response.status() == StatusCode::NOT_MODIFIED {
            let cached = old.ok_or_else(|| InvalidInput("304 without cached document".into()))?;
            return Ok(serde_json::from_slice(&cached.raw)?);
        }
        let etag = response
            .headers()
            .get("etag")
            .and_then(|h| h.to_str().ok())
            .map(str::to_owned);
        let raw = Bytes::from(read_bytes(response, 32 << 20).await?);
        let doc = serde_json::from_slice(&raw)?;
        if !valid(&doc) {
            return Err(InvalidInput(format!("invalid market {name}")));
        }
        let mut cache = self.cache.lock().unwrap();
        if let Some(etag) = etag {
            cache.insert(name, Cached { etag, raw });
        } else {
            cache.remove(name);
        }
        Ok(doc)
    }

    pub async fn fetch_index(&self) -> Result<MarketIndex> {
        self.document("index", |doc: &MarketIndex| {
            doc.schema == 1
                && doc.tenant == self.market
                && doc.plugins.iter().all(|p| KEY.is_match(&p.id))
        })
        .await
    }

    pub async fn fetch_revocations(&self) -> Result<MarketRevocations> {
        self.document("revocations", |doc: &MarketRevocations| {
            doc.schema == 1
                && doc.tenant == self.market
                && doc.items.iter().all(|r| {
                    KEY.is_match(&r.id)
                        && matches!(r.action.as_str(), "warn" | "disable")
                        && !r.versions.is_empty()
                        && r.versions
                            .iter()
                            .all(|v| v == "*" || Version::parse(v).is_some())
                })
        })
        .await
    }

    pub async fn resolve_version(
        &self,
        id: &str,
        host: &MarketHost,
    ) -> Result<Option<ResolvedVersion>> {
        let detail = self.get_plugin(id).await?;
        Ok(self
            .fetch_revocations()
            .await?
            .select_version(id, &detail.versions, host))
    }

    pub async fn check_updates(
        &self,
        installed: &BTreeMap<String, String>,
        host: &MarketHost,
    ) -> Result<BTreeMap<String, MarketUpdate>> {
        let (index, rev) = tokio::try_join!(self.fetch_index(), self.fetch_revocations())?;
        if index.revision != rev.revision {
            return Err(InvalidInput("market revisions differ; retry later".into()));
        }
        let catalog: BTreeMap<_, _> = index
            .plugins
            .iter()
            .map(|p| (p.id.as_str(), p.versions.as_slice()))
            .collect();
        let mut out = BTreeMap::new();
        for (id, version) in installed {
            let versions = catalog.get(id.as_str()).copied().unwrap_or_default();
            let mut update = rev.select_version(id, versions, host);
            if update.is_none() && versions.len() >= 20 {
                let detail = self.get_plugin(id).await?;
                update = rev.select_version(id, &detail.versions, host)
            }
            let update = update.filter(|selected| {
                Version::parse(version)
                    .zip(Version::parse(&selected.version.version))
                    .is_some_and(|(old, new)| new.compare(&old).is_gt())
            });
            out.insert(
                id.clone(),
                MarketUpdate {
                    installed: version.clone(),
                    revocation: rev.match_version(id, version).cloned(),
                    update,
                },
            );
        }
        Ok(out)
    }

    /// Raw bundle export. Resolve and verify members separately for installation.
    pub async fn download_collection(&self, id: &str) -> Result<Vec<u8>> {
        let response = self
            .http
            .get(format!("{}/collections/{}/download", self.api, key(id)?))
            .headers(self.api_headers.clone())
            .query(&[("platform", MarketPlatform::current())])
            .send()
            .await?;
        let bytes = read_bytes(response, 257 << 20).await?;
        if !bytes.starts_with(b"PK\x03\x04") {
            return Err(InvalidInput("invalid collection ZIP".into()));
        }
        Ok(bytes)
    }

    pub async fn download_verified(&self, selected: &ResolvedVersion) -> Result<Vec<u8>> {
        let v = &selected.version;
        if !v.supports_current_platform() {
            return Err(InvalidInput("incompatible plugin platform".into()));
        }
        if selected.market != self.market
            || !KEY.is_match(&selected.id)
            || Version::parse(&v.version).is_none()
            || v.size == 0
            || v.size > 32 << 20
            || v.sha256.len() != 64
            || !base_url(&v.url)?.starts_with(&format!("{}/", self.cdn))
        {
            return Err(InvalidInput("invalid selected version or CDN URL".into()));
        }
        let rev = self.fetch_revocations().await?;
        if let Some(rule) = rev.match_version(&selected.id, &v.version) {
            if rule.action == "disable"
                || selected.warning.as_ref().map(|w| &w.reason) != Some(&rule.reason)
            {
                return Err(InvalidInput(
                    "revocation changed; resolve the version again".into(),
                ));
            }
        }
        let bytes = read_bytes(self.http.get(&v.url).send().await?, v.size).await?;
        if bytes.len() as u64 != v.size
            || !hex::encode(Sha256::digest(&bytes)).eq_ignore_ascii_case(&v.sha256)
        {
            return Err(InvalidInput("package size or SHA-256 mismatch".into()));
        }
        Ok(bytes)
    }
}
