package umbra

type MarketCategory struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Icon    string `json:"icon"`
	Enabled bool   `json:"enabled"`
}

type MarketBanner struct {
	ImageURL string `json:"image_url"`
	LinkURL  string `json:"link_url,omitempty"`
	Alt      string `json:"alt,omitempty"`
}

type PublicPlugin struct {
	Platforms       []MarketPlatform  `json:"platforms,omitempty"`
	AuthorAvatarURL string            `json:"author_avatar_url,omitempty"`
	ID              string            `json:"id"`
	Market          string            `json:"market"`
	Name            map[string]string `json:"name"`
	Description     map[string]string `json:"description"`
	Author          string            `json:"author"`
	IconURL         string            `json:"icon_url"`
	Homepage        string            `json:"homepage"`
	Repository      string            `json:"repository"`
	License         string            `json:"license"`
	Keywords        []string          `json:"keywords"`
	Categories      []string          `json:"categories"`
	Installs        uint64            `json:"installs"`
	LatestVersion   string            `json:"latest_version"`
	UpdatedAt       string            `json:"updated_at"`
}

// MarketPlatform identifies the OS and CPU of a plugin host.
type MarketPlatform string

const (
	DarwinAMD64  MarketPlatform = "darwin-amd64"
	DarwinARM64  MarketPlatform = "darwin-arm64"
	LinuxAMD64   MarketPlatform = "linux-amd64"
	LinuxARM64   MarketPlatform = "linux-arm64"
	WindowsAMD64 MarketPlatform = "windows-amd64"
	WindowsARM64 MarketPlatform = "windows-arm64"
)

func (p MarketPlatform) Valid() bool {
	switch p {
	case DarwinAMD64, DarwinARM64, LinuxAMD64, LinuxARM64, WindowsAMD64, WindowsARM64:
		return true
	}
	return false
}

type MarketVersion struct {
	Platforms   []MarketPlatform  `json:"platforms,omitempty"`
	Version     string            `json:"version"`
	APIVersion  int               `json:"api_version"`
	Engines     map[string]string `json:"engines"`
	URL         string            `json:"url"`
	SHA256      string            `json:"sha256"`
	Size        uint64            `json:"size"`
	Changelog   string            `json:"changelog"`
	PublishedAt *string           `json:"published_at,omitempty"`
}

type PublicPluginDetail struct {
	PublicPlugin
	Versions []MarketVersion `json:"versions"`
}

type PluginPage struct {
	Items    []PublicPlugin `json:"items"`
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}

type CollectionPluginPreview struct {
	PluginKey string            `json:"plugin_key"`
	Name      map[string]string `json:"name"`
	IconURL   string            `json:"icon_url"`
}

type CollectionPluginItem struct {
	Platforms     []MarketPlatform  `json:"platforms,omitempty"`
	PluginID      uint64            `json:"plugin_id"`
	PluginKey     string            `json:"plugin_key"`
	Name          map[string]string `json:"name"`
	Description   map[string]string `json:"description"`
	Author        string            `json:"author"`
	IconURL       string            `json:"icon_url"`
	Categories    []string          `json:"categories"`
	Installs      uint64            `json:"installs"`
	LatestVersion string            `json:"latest_version"`
	DownloadURL   string            `json:"download_url"`
	Status        string            `json:"status"`
	Available     bool              `json:"available"`
}

type PublicCollection struct {
	IconURL              string                    `json:"icon_url,omitempty"`
	AuthorAvatarURL      string                    `json:"author_avatar_url,omitempty"`
	ID                   string                    `json:"id"`
	Market               string                    `json:"market"`
	Name                 string                    `json:"name"`
	Description          string                    `json:"description"`
	Author               string                    `json:"author"`
	PluginCount          int                       `json:"plugin_count"`
	AvailablePluginCount int                       `json:"available_plugin_count"`
	Downloads            uint64                    `json:"downloads"`
	PreviewPlugins       []CollectionPluginPreview `json:"preview_plugins"`
	UpdatedAt            string                    `json:"updated_at"`
}

type PublicCollectionDetail struct {
	PublicCollection
	Plugins []CollectionPluginItem `json:"plugins"`
}

type CollectionPage struct {
	Items    []PublicCollection `json:"items"`
	Total    int64              `json:"total"`
	Page     int                `json:"page"`
	PageSize int                `json:"page_size"`
}

type IndexPlugin struct {
	ID          string            `json:"id"`
	Name        map[string]string `json:"name"`
	Description map[string]string `json:"description"`
	Author      string            `json:"author"`
	Icon        string            `json:"icon"`
	Homepage    string            `json:"homepage"`
	Repository  string            `json:"repository"`
	License     string            `json:"license"`
	Keywords    []string          `json:"keywords"`
	Categories  []string          `json:"categories"`
	Installs    uint64            `json:"installs"`
	UpdatedAt   string            `json:"updated_at"`
	Versions    []MarketVersion   `json:"versions"`
}

type IndexCollection struct {
	Icon        string   `json:"icon,omitempty"`
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Author      string   `json:"author"`
	Plugins     []string `json:"plugins"`
	Downloads   uint64   `json:"downloads"`
	UpdatedAt   string   `json:"updated_at"`
}

type MarketIndex struct {
	Schema      int               `json:"schema"`
	Tenant      string            `json:"tenant"`
	Revision    uint64            `json:"revision"`
	GeneratedAt string            `json:"generated_at"`
	Plugins     []IndexPlugin     `json:"plugins"`
	Collections []IndexCollection `json:"collections"`
}

type MarketRevocation struct {
	ID        string   `json:"id"`
	Versions  []string `json:"versions"`
	Action    string   `json:"action"`
	Reason    string   `json:"reason"`
	RevokedAt string   `json:"revoked_at"`
}

type MarketRevocations struct {
	Schema      int                `json:"schema"`
	Tenant      string             `json:"tenant"`
	Revision    uint64             `json:"revision"`
	GeneratedAt string             `json:"generated_at"`
	Items       []MarketRevocation `json:"items"`
}
