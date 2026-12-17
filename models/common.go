package models

import (
	"time"
)

type Session struct {
	UserID  int64
	Expires time.Time
}

type Image struct {
	ID        string `json:"id"`
	MIME      string `json:"mime"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Size      int    `json:"size"`
	SHA256    string `json:"sha256"`
	Created   string `json:"created_at"`
	Original  string `json:"original_url"`
	Thumbnail string `json:"thumbnail_url"`
	Preview   string `json:"preview_url"`
}

func (i *Image) Links() {
	base := "/api/v2/images/" + i.ID + "/"
	i.Original = base + "original"
	i.Thumbnail = base + "thumbnail"
	i.Preview = i.Original
	if max(i.Width, i.Height) > 2000 {
		i.Preview = base + "preview"
	}
}

type Device struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Created string `json:"created_at"`
}
