package images

import "time"

type UploadResponse struct {
	ID          string `json:"id"`
	Bucket      string `json:"bucket"`
	ObjectPath  string `json:"object_path"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

type SignedURLResponse struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// EntityImageResponse is returned when an entity's current image is set.
type EntityImageResponse struct {
	ImageID    string `json:"image_id"`
	ObjectPath string `json:"object_path"`
}

// EntitySignedURLResponse is returned when reading an entity's current
// image: the image id plus a short-lived download URL.
type EntitySignedURLResponse struct {
	ImageID   string    `json:"image_id"`
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}
