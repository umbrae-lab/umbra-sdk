use httpmock::{
    Method::{GET, POST},
    MockServer,
};
use serde_json::{json, Value};
use std::collections::BTreeMap;
use umbra_sdk::{MarketClient, MarketConfig, MarketHost, MarketPlatform, MarketQuery};

fn fixture(s: &MockServer) -> Value {
    serde_json::from_str(
        &include_str!("../../testdata/market.json").replace("CDN_ROOT", &s.base_url()),
    )
    .unwrap()
}

fn client(s: &MockServer) -> MarketClient {
    MarketClient::new(MarketConfig {
        market: "lunabox".into(),
        client_id: "lunabox-desktop".into(),
        client_version: Some("2.1.0".into()),
        base_url: s.base_url(),
        ..Default::default()
    })
    .unwrap()
}

#[test]
fn requires_client_id() {
    for id in ["", "bad id"] {
        assert!(MarketClient::new(MarketConfig {
            base_url: "https://api.test".into(),
            market: "lunabox".into(),
            client_id: id.into(),
            ..Default::default()
        })
        .is_err());
    }
}

fn host() -> MarketHost {
    MarketHost {
        api_version: 1,
        version: "2.1.5-beta".into(),
        ..Default::default()
    }
}

async fn catalog(s: &MockServer, f: &Value) {
    let mut detail = f["plugin"].clone();
    let mut versions = f["index"]["plugins"][0]["versions"].clone();
    let mut old = versions[0].clone();
    old["version"] = json!("0.9.0");
    old["api_version"] = json!(1);
    old["engines"] = json!({});
    old["changelog"] = json!("notes");
    versions.as_array_mut().unwrap().push(old);
    detail["versions"] = versions;
    let mut collection = f["collection"].clone();
    collection["plugins"] = json!([f["member"]]);
    let page = |item: &Value| json!({"items":[item],"page":1,"total":1,"page_size":20});
    for (path, data) in [
        (
            "categories",
            page(&json!({"key":"metadata","icon":"","enabled":true,"label":"Metadata"})),
        ),
        (
            "banners",
            page(&json!({"image_url":"image","link_url":"/starter"})),
        ),
        ("plugins", page(&f["plugin"])),
        ("plugins/example", detail),
        ("collections", page(&f["collection"])),
        ("collections/starter", collection),
    ] {
        s.mock_async(|when, then| {
            let mut request = when
                .method(GET)
                .path(format!("/api/v1/market/lunabox/{path}"))
                .header_missing("authorization")
                .header_missing("cookie")
                .header("x-umbra-client-id", "lunabox-desktop")
                .header("x-umbra-client-version", "2.1.0")
                .header("x-umbra-sdk", "umbra-rust")
                .header("x-umbra-sdk-version", env!("CARGO_PKG_VERSION"));
            if path == "plugins" {
                request = request
                    .query_param("q", "a+b")
                    .query_param("page", "2")
                    .query_param("page_size", "7")
                    .query_param("sort", "updated")
                    .query_param("category", "metadata");
            }
            let _ = request;
            then.status(200)
                .json_body(json!({"code":0,"msg":"ok","data":data}));
        })
        .await;
    }
    for path in [
        "/example.zip",
        "/api/v1/market/lunabox/collections/starter/download",
    ] {
        s.mock_async(|when, then| {
            let request = when.method(GET).path(path).header_missing("authorization");
            if path.ends_with("/download") {
                let request = request.header("x-umbra-client-id", "lunabox-desktop");
                if let Some(target) = MarketPlatform::current() {
                    request.query_param("platform", json!(target).as_str().unwrap());
                }
            } else {
                request
                    .header_missing("x-umbra-client-id")
                    .header_missing("x-umbra-sdk");
            }
            then.status(200).body(f["payload"].as_str().unwrap());
        })
        .await;
    }
    s.mock_async(|when, then| {
        when.method(GET)
            .path("/market/lunabox/v1/index.json")
            .header_missing("x-umbra-client-id");
        then.status(200).json_body(f["index"].clone());
    })
    .await;
    s.mock_async(|when, then| {
        when.method(GET)
            .path("/market/lunabox/v1/revocations.json")
            .header_missing("x-umbra-client-id")
            .header_missing("If-None-Match");
        then.status(200)
            .header("ETag", "\"r8\"")
            .json_body(f["revocations"].clone());
    })
    .await;
}

#[tokio::test]
async fn anonymous_market() {
    let s = MockServer::start_async().await;
    let f = fixture(&s);
    catalog(&s, &f).await;
    let c = client(&s);
    assert_eq!(c.categories().await.unwrap()[0].key, "metadata");
    assert_eq!(
        c.banners().await.unwrap()[0].link_url.as_deref(),
        Some("/starter")
    );
    let q = MarketQuery {
        q: "a+b".into(),
        category: "metadata".into(),
        sort: "updated".into(),
        page: 2,
        page_size: 7,
    };
    assert_eq!(c.list_plugins(&q).await.unwrap().items[0].installs, 7);
    assert_eq!(
        c.get_plugin("example")
            .await
            .unwrap()
            .versions
            .last()
            .unwrap()
            .changelog
            .as_deref(),
        Some("notes")
    );
    assert_eq!(
        c.list_collections(&MarketQuery::default())
            .await
            .unwrap()
            .items[0]
            .plugin_count,
        1
    );
    assert!(c.get_collection("starter").await.unwrap().plugins[0].available);
    assert_eq!(c.download_collection("starter").await.unwrap().len(), 8);
    s.mock_async(|when, then| {
        when.method(POST)
            .path("/api/v1/market/lunabox/plugins/example/installs")
            .header("x-umbra-client-id", "lunabox-desktop")
            .header_missing("authorization")
            .json_body(json!({"version":"1.0.0","installation_id":"installation"}));
        then.status(200)
            .json_body(json!({"code":0,"msg":"ok","data":{"counted":false}}));
    })
    .await;
    assert!(!c
        .record_install("example", "1.0.0", "installation")
        .await
        .unwrap());
    assert!(c.get_plugin("../author").await.is_err());
}

#[tokio::test]
async fn platform_selection_and_download() {
    let s = MockServer::start_async().await;
    let mut f = fixture(&s);
    let other = if MarketPlatform::current() == Some(MarketPlatform::DarwinArm64) {
        "windows-amd64"
    } else {
        "darwin-arm64"
    };
    for version in f["index"]["plugins"][0]["versions"].as_array_mut().unwrap() {
        version["platforms"] = json!([other]);
    }
    catalog(&s, &f).await;
    let client = client(&s);
    let rev = client.fetch_revocations().await.unwrap();
    let mut index = client.fetch_index().await.unwrap();
    let versions = &mut index.plugins[0].versions;
    assert!(rev.select_version("example", versions, &host()).is_none());
    for v in versions.iter_mut() {
        v.platforms = MarketPlatform::current().map(|p| vec![p]);
    }
    let mut selected = rev.select_version("example", versions, &host()).unwrap();
    selected.version.platforms = Some(serde_json::from_value(json!([other])).unwrap());
    assert!(client
        .download_verified(&selected)
        .await
        .unwrap_err()
        .to_string()
        .contains("platform"));
}

#[tokio::test]
async fn verified_download_and_updates() {
    let s = MockServer::start_async().await;
    let f = fixture(&s);
    catalog(&s, &f).await;
    let revalidated = s
        .mock_async(|when, then| {
            when.method(GET)
                .path("/market/lunabox/v1/revocations.json")
                .header_missing("x-umbra-client-id")
                .header("If-None-Match", "\"r8\"");
            then.status(304);
        })
        .await;
    let c = client(&s);
    let selected = c
        .resolve_version("example", &host())
        .await
        .unwrap()
        .unwrap();
    assert_eq!(selected.version.version, "1.10.0-rc.10");
    assert_eq!(selected.warning.as_ref().unwrap().action, "warn");
    assert_eq!(c.download_verified(&selected).await.unwrap().len(), 8);
    revalidated.assert_calls_async(1).await;
    let installed = BTreeMap::from([
        ("local".into(), "1.0.0".into()),
        ("example".into(), "1.9.9".into()),
    ]);
    let updates = c.check_updates(&installed, &host()).await.unwrap();
    assert_eq!(
        updates["example"].update.as_ref().unwrap().version.version,
        "1.10.0-rc.10"
    );
    assert_eq!(
        updates["local"].revocation.as_ref().unwrap().action,
        "disable"
    );
    let mut bad = selected.clone();
    bad.version.sha256 = "0".repeat(64);
    assert!(c.download_verified(&bad).await.is_err());
    bad = selected.clone();
    bad.version.size = 7;
    assert!(c.download_verified(&bad).await.is_err());
    bad = selected;
    bad.version.version = "1.10.0".into();
    assert!(c.download_verified(&bad).await.is_err());
}

#[tokio::test]
async fn falls_back_to_history_and_rejects_inconsistent_snapshots() {
    for case in ["history", "tenant", "revision"] {
        let s = MockServer::start_async().await;
        let mut f = fixture(&s);
        match case {
            "history" => {
                let versions = &mut f["index"]["plugins"][0]["versions"];
                let mut release = versions[0].clone();
                release["api_version"] = json!(2);
                *versions = Value::Array(vec![release; 20]);
            }
            "tenant" => f["index"]["tenant"] = json!("other"),
            _ => f["revocations"]["revision"] = json!(9),
        }
        catalog(&s, &f).await;
        let installed = BTreeMap::from([("example".into(), "0.1.0".into())]);
        let result = client(&s).check_updates(&installed, &host()).await;
        if case == "history" {
            assert_eq!(
                result.unwrap()["example"]
                    .update
                    .as_ref()
                    .unwrap()
                    .version
                    .version,
                "0.9.0"
            );
        } else {
            assert!(result.is_err());
        }
    }
}
