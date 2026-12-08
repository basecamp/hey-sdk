use std::env;
use std::path::{Path, PathBuf};

use serde::{Deserialize, Serialize};
use url::Url;

use crate::error::Error;

/// Where HEY is when nothing says otherwise.
pub const DEFAULT_BASE_URL: &str = "https://app.hey.com";
/// The OAuth client HEY registers for its own SDKs and CLI.
pub const DEFAULT_OAUTH_CLIENT_ID: &str = "khMWSVDVSq78oyKA3KtxmYRv";

/// What a client needs to know before it can talk to HEY.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct Config {
    /// Where HEY is: [`DEFAULT_BASE_URL`], or a HEY running on this machine.
    pub base_url: String,
    /// The OAuth client to sign in as.
    pub oauth_client_id: String,
    /// Where the response cache keeps its files.
    pub cache_dir: PathBuf,
    /// Whether JSON reads are cached on disk between runs.
    pub cache_enabled: bool,
    /// Whether a base URL off this machine may be plain HTTP, for a HEY with no certificate
    /// to get, such as one reached over a private network. Credentials then go to it
    /// unencrypted, and only to it: any other endpoint must still be HTTPS.
    pub allow_plain_http: bool,
}

impl Default for Config {
    fn default() -> Config {
        Config {
            base_url: DEFAULT_BASE_URL.to_string(),
            oauth_client_id: DEFAULT_OAUTH_CLIENT_ID.to_string(),
            cache_dir: default_cache_dir(),
            cache_enabled: false,
            allow_plain_http: false,
        }
    }
}

impl Config {
    /// Reads a JSON config file over the defaults. A missing file answers the defaults.
    pub fn load(path: &Path) -> Result<Config, Error> {
        match std::fs::read(path) {
            Ok(bytes) => serde_json::from_slice(&bytes)
                .map_err(|error| Error::usage(format!("{}: {error}", path.display()))),
            Err(error) if error.kind() == std::io::ErrorKind::NotFound => Ok(Config::default()),
            Err(error) => Err(Error::usage(format!("{}: {error}", path.display()))),
        }
    }

    /// Lets `HEY_BASE_URL`, `HEY_OAUTH_CLIENT_ID`, `HEY_CACHE_DIR`, `HEY_CACHE_ENABLED` and
    /// `HEY_ALLOW_PLAIN_HTTP` override whatever is set. An empty variable counts as unset.
    #[must_use]
    pub fn with_env(mut self) -> Config {
        if let Some(value) = env_value("HEY_BASE_URL") {
            self.base_url = value;
        }
        if let Some(value) = env_value("HEY_OAUTH_CLIENT_ID") {
            self.oauth_client_id = value;
        }
        if let Some(value) = env_value("HEY_CACHE_DIR") {
            self.cache_dir = PathBuf::from(value);
        }
        if let Some(value) = env_value("HEY_CACHE_ENABLED") {
            self.cache_enabled = value.eq_ignore_ascii_case("true") || value == "1";
        }
        if let Some(value) = env_value("HEY_ALLOW_PLAIN_HTTP") {
            self.allow_plain_http = value.eq_ignore_ascii_case("true") || value == "1";
        }
        self
    }

    /// Points the client at another HEY, such as one running on this machine.
    #[must_use]
    pub fn with_base_url(mut self, base_url: impl Into<String>) -> Config {
        self.base_url = base_url.into();
        self
    }

    /// Turns the on-disk response cache on or off.
    #[must_use]
    pub fn with_cache_enabled(mut self, enabled: bool) -> Config {
        self.cache_enabled = enabled;
        self
    }

    /// Lets the base URL be plain HTTP off this machine; see
    /// [`allow_plain_http`](Config::allow_plain_http).
    #[must_use]
    pub fn with_plain_http_allowed(mut self, allowed: bool) -> Config {
        self.allow_plain_http = allowed;
        self
    }

    /// The base URL without a trailing slash: the key credentials are stored under.
    pub fn origin(&self) -> &str {
        self.base_url.trim_end_matches('/')
    }

    /// Where credentials may go over plain HTTP besides this machine: the base URL, when
    /// [`allow_plain_http`](Config::allow_plain_http) is set and it parses.
    pub fn plain_http_to(&self) -> Option<Url> {
        if self.allow_plain_http {
            Url::parse(&self.base_url).ok()
        } else {
            None
        }
    }
}

fn env_value(name: &str) -> Option<String> {
    env::var(name).ok().filter(|value| !value.is_empty())
}

/// Where the response cache goes when nothing says otherwise: `$XDG_CACHE_HOME/hey`,
/// falling back to `~/.cache/hey`.
pub fn default_cache_dir() -> PathBuf {
    xdg_dir("XDG_CACHE_HOME", ".cache").join("hey")
}

/// Where credentials and settings go when nothing says otherwise: `$XDG_CONFIG_HOME/hey`,
/// falling back to `~/.config/hey`. Shared with hey-cli.
pub fn default_config_dir() -> PathBuf {
    xdg_dir("XDG_CONFIG_HOME", ".config").join("hey")
}

fn xdg_dir(variable: &str, fallback: &str) -> PathBuf {
    match env_value(variable) {
        Some(value) => PathBuf::from(value),
        None => env::home_dir()
            .unwrap_or_else(|| PathBuf::from("."))
            .join(fallback),
    }
}
