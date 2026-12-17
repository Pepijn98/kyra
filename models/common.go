package models

import (
	"time"

	"github.com/google/uuid"
)

type Session struct {
	UserID  uuid.UUID
	IsOwner bool
	Expires time.Time
}

type Image struct {
	Name      string `json:"name,omitempty"`
	URL       string `json:"url,omitempty"`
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

func (i *Image) Links(origin string, userID uuid.UUID) {
	if i.Name != "" {
		user := userID.String()
		i.Original = "/images/" + user + "/" + i.Name
		i.URL = origin + i.Original
		i.Thumbnail = "/thumbnails/" + user + "/" + i.ID + ".jpeg"
		i.Preview = i.Original
		if max(i.Width, i.Height) > 2000 {
			i.Preview = "/previews/" + user + "/" + i.ID + ".jpeg"
		}
		return
	}
	// Older originals were never intended to be public.

	base := "/api/v2/images/" + i.ID + "/"
	i.Original = base + "original"
	i.Thumbnail = base + "thumbnail"
	i.Preview = i.Original
	if max(i.Width, i.Height) > 2000 {
		i.Preview = base + "preview"
	}
}

type File struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Size    int    `json:"size"`
	Created string `json:"created_at"`
	URL     string `json:"url"`
}
