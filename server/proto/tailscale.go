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
	UpdateVersion string `json:"updateVersion"` // set if it can be installed: not installed yet, or outdated
	Updating      bool   `json:"updating"`
	ViaTailscale  bool   `json:"viaTailscale"` // this request came in over Tailscale
}

type LoginTailscaleRsp struct {
	Url string `json:"url"`
}
