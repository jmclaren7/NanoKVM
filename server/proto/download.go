package proto

type DownloadImageReq struct {
	File      string `json:"file" validate:"required"`
	SHA256Sum string `json:"sha256sum"`
}

type ImageEnabledRsp struct {
	Enabled bool `json:"enabled"`
}

type StatusImageRsp struct {
	Status     string `json:"status"`
	Reason     string `json:"reason,omitempty"` // why the last download failed, when the owner can act on it
	File       string `json:"file"`             // file name of the image being transferred
	Percentage string `json:"percentage"`
	Loaded     int64  `json:"loaded"` // bytes transferred so far
	Total      int64  `json:"total"`  // expected bytes, 0 when unknown
}
