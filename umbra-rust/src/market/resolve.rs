use super::types::*;
use regex::Regex;
use std::{cmp::Ordering, sync::LazyLock};

impl MarketVersion {
    pub fn supports_current_platform(&self) -> bool {
        self.platforms.as_ref().is_none_or(|platforms| {
            MarketPlatform::current().is_some_and(|p| platforms.contains(&p))
        })
    }
}

#[derive(Clone, Debug, Default)]
pub struct MarketHost {
    pub api_version: u32,
    pub version: String,
    /// Defaults to the configured market.
    pub engine: Option<String>,
    pub match_engine: Option<fn(&str, &str) -> bool>,
}

#[derive(Debug, Clone)]
pub struct ResolvedVersion {
    pub market: String,
    pub id: String,
    pub version: MarketVersion,
    pub warning: Option<MarketRevocation>,
}

#[derive(Debug, Clone)]
pub struct MarketUpdate {
    pub installed: String,
    pub revocation: Option<MarketRevocation>,
    pub update: Option<ResolvedVersion>,
}

static SEMVER: LazyLock<Regex> = LazyLock::new(|| {
    Regex::new(r"^v?(0|[1-9][0-9]*)(?:\.(0|[1-9][0-9]*))?(?:\.(0|[1-9][0-9]*))?(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$").unwrap()
});

fn numeric(id: &str) -> bool {
    id.bytes().all(|b| b.is_ascii_digit())
}

// Compare decimal strings without truncating large identifiers.
fn compare_id(a: &str, b: &str) -> Ordering {
    match (numeric(a), numeric(b)) {
        (true, true) => a.len().cmp(&b.len()).then(a.cmp(b)),
        (true, false) => Ordering::Less,
        (false, true) => Ordering::Greater,
        _ => a.cmp(b),
    }
}

pub(super) struct Version<'a> {
    core: [&'a str; 3],
    pre: Vec<&'a str>,
}

impl<'a> Version<'a> {
    pub(super) fn parse(s: &'a str) -> Option<Self> {
        let parts = SEMVER.captures(s)?;
        let core = std::array::from_fn(|i| parts.get(i + 1).map_or("0", |m| m.as_str()));
        let pre: Vec<_> = parts
            .get(4)
            .map(|m| m.as_str().split('.').collect())
            .unwrap_or_default();
        if pre
            .iter()
            .any(|s| s.len() > 1 && s.starts_with('0') && numeric(s))
        {
            return None;
        }
        Some(Self { core, pre })
    }

    pub(super) fn compare(&self, other: &Self) -> Ordering {
        for (a, b) in self.core.iter().zip(other.core) {
            let n = compare_id(a, b);
            if !n.is_eq() {
                return n;
            }
        }
        if self.pre.is_empty() || other.pre.is_empty() {
            return other.pre.len().cmp(&self.pre.len());
        }
        for (a, b) in self.pre.iter().zip(&other.pre) {
            let n = compare_id(a, b);
            if !n.is_eq() {
                return n;
            }
        }
        self.pre.len().cmp(&other.pre.len())
    }

    fn matches(&self, term: &str) -> bool {
        if term == "*" {
            return true;
        }
        let rhs = term.trim_start_matches(['<', '>', '=', '^', '~']);
        let op = &term[..term.len() - rhs.len()];
        let Some(target) = Version::parse(rhs) else {
            return false;
        };
        let n = self.compare(&target);
        match op {
            "" | "=" => n.is_eq(),
            "<" => n.is_lt(),
            "<=" => n.is_le(),
            ">" => n.is_gt(),
            ">=" => n.is_ge(),
            "^" => n.is_ge() && self.core[0] == target.core[0],
            "~" => n.is_ge() && self.core[..2] == target.core[..2],
            _ => false,
        }
    }
}

fn matches_engine(version: &str, expr: &str) -> bool {
    if matches!(expr.trim(), "" | "*") || version.eq_ignore_ascii_case("dev") {
        return true;
    }
    let Some(mut host) = Version::parse(version) else {
        return false;
    };
    host.pre.clear();
    expr.split("||").any(|branch| {
        !branch.trim().is_empty() && branch.split_whitespace().all(|t| host.matches(t))
    })
}

impl MarketRevocations {
    /// Includes local installations. A disable rule overrides all warnings.
    pub fn match_version(&self, id: &str, version: &str) -> Option<&MarketRevocation> {
        let current = Version::parse(version);
        let mut warning = None;
        for item in self.items.iter().filter(|item| item.id == id) {
            if item.versions.iter().any(|v| {
                v == "*"
                    || current.as_ref().is_some_and(|n| {
                        Version::parse(v).is_some_and(|other| n.compare(&other).is_eq())
                    })
            }) {
                if item.action == "disable" {
                    return Some(item);
                }
                warning = Some(item)
            }
        }
        warning
    }

    pub fn select_version(
        &self,
        id: &str,
        versions: &[MarketVersion],
        host: &MarketHost,
    ) -> Option<ResolvedVersion> {
        let engine = host.engine.as_deref().unwrap_or(&self.tenant);
        let compatible = host.match_engine.unwrap_or(matches_engine);
        versions
            .iter()
            .filter_map(|v| {
                let parsed = Version::parse(&v.version)?;
                let range = v.engines.get(engine).map_or("", String::as_str);
                if v.api_version == 0
                    || v.api_version != host.api_version
                    || !v.supports_current_platform()
                    || !compatible(&host.version, range)
                {
                    return None;
                }
                let warning = self.match_version(id, &v.version);
                if warning.is_some_and(|r| r.action == "disable") {
                    return None;
                }
                Some((parsed, v, warning))
            })
            .max_by(|a, b| a.0.compare(&b.0))
            .map(|(_, v, w)| ResolvedVersion {
                market: self.tenant.clone(),
                id: id.to_owned(),
                version: v.clone(),
                warning: w.cloned(),
            })
    }
}
