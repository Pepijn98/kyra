package config

import (
	"flag"
)

type Config struct {
	DataDir, OwnerEmail string
	Port                int
}

func Parse() Config {
	var cfg Config
	flag.StringVar(&cfg.DataDir, "data", "kyra-data", "private storage directory")
	flag.StringVar(&cfg.OwnerEmail, "init", "", "initialize a new directory with this owner email and exit")
	flag.IntVar(&cfg.Port, "port", 8080, "loopback port")
	flag.Parse()
	return cfg
}
