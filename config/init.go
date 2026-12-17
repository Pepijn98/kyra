package config

import (
	"flag"
	"time"
)

const DefaultInviteTTL = 7 * 24 * time.Hour

type Config struct {
	DataDir, OwnerEmail, UploadDir string
	Port                           int
	InviteTTL                      time.Duration
}

func Parse() Config {
	var cfg Config
	flag.StringVar(&cfg.DataDir, "data", "kyra-data", "private storage directory")
	flag.StringVar(&cfg.OwnerEmail, "init", "", "initialize a new directory with this owner email and exit")
	flag.IntVar(&cfg.Port, "port", 8080, "loopback port")
	flag.DurationVar(&cfg.InviteTTL, "invite-ttl", DefaultInviteTTL, "lifetime for new and migrated invitations (e.g. 48h)")
	flag.StringVar(&cfg.UploadDir, "uploads", ".", "parent directory of images, thumbnails, previews and files")
	flag.Parse()
	return cfg
}
