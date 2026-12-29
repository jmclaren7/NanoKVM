package proto

type TailscaleState string

const (
	TailscaleNotInstall TailscaleState = "notInstall"
	TailscaleNotRunning TailscaleState = "notRunning"
	TailscaleNotLogin   TailscaleState = "notLogin"
	TailscaleStopped    TailscaleState = "stopped"
	TailscaleRunning    TailscaleState = "running"
)

type GetTailscaleStatusRsp struct {
	State   TailscaleState `json:"state"`
	Name    string         `json:"name"`
	IP      string         `json:"ip"`
	Account string         `json:"account"`

	Version       string `json:"version"`       // installed, empty if unknown
	UpdateVersion string `json:"updateVersion"` // set if an update is available
	Updating      bool   `json:"updating"`
	ViaTailscale  bool   `json:"viaTailscale"` // this request came in over Tailscale
}

type LoginTailscaleRsp struct {
	Url string `json:"url"`
}
