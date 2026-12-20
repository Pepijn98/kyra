package config

import (
	"flag"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const DefaultInviteTTL = 7 * 24 * time.Hour

type Config struct {
	DataDir, OwnerEmail, UploadDir string
	PublicOrigin                   string
	Port                           int
	InviteTTL                      time.Duration
}

func Parse() (Config, error) {
	var cfg Config
	flag.StringVar(&cfg.DataDir, "data", "kyra-data", "private storage directory")
	flag.StringVar(&cfg.OwnerEmail, "init", "", "initialize a new directory with this owner email and exit")
	flag.IntVar(&cfg.Port, "port", 8080, "loopback port")
	flag.DurationVar(&cfg.InviteTTL, "invite-ttl", DefaultInviteTTL, "lifetime for new and migrated invitations (e.g. 48h)")
	flag.StringVar(&cfg.UploadDir, "uploads", ".", "parent directory of images, thumbnails, previews and files")
	flag.StringVar(&cfg.PublicOrigin, "public-origin", "", "public HTTPS origin for upload and ShareX URLs")
	flag.Parse()
	if cfg.PublicOrigin != "" {
		origin, err := url.Parse(cfg.PublicOrigin)
		if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil ||
			origin.RawQuery != "" || origin.ForceQuery || strings.Contains(cfg.PublicOrigin, "#") ||
			(origin.EscapedPath() != "" && origin.EscapedPath() != "/") {
			return Config{}, fmt.Errorf("-public-origin must be an HTTPS origin without credentials, path, query or fragment")
		}
		cfg.PublicOrigin = "https://" + origin.Host
	}
	return cfg, nil
}
