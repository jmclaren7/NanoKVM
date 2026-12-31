package proto

type GetMCPConfigRsp struct {
	Enabled       bool     `json:"enabled"`
	Keys          []MCPKey `json:"keys"`
	ControlMode   string   `json:"controlMode"`
	Transitioning bool     `json:"transitioning"`
}

// MCPKey describes an API key. The key itself is only in CreateMCPKeyRsp.
type MCPKey struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Owner     string `json:"owner"`     // empty for the shared key of an earlier version
	CreatedAt int64  `json:"createdAt"` // Unix time, 0 if not known
	ExpiresAt int64  `json:"expiresAt"` // Unix time, 0 for never
	Expired   bool   `json:"expired"`
	CanRevoke bool   `json:"canRevoke"`
}

type SetMCPConfigReq struct {
	Enabled *bool `json:"enabled" form:"enabled" validate:"required"`
}

type CreateMCPKeyReq struct {
	Name          string `json:"name" form:"name" validate:"required"`
	ExpiresInDays int    `json:"expiresInDays" form:"expiresInDays"` // 0: never
}

type CreateMCPKeyRsp struct {
	Key string `json:"key"`
}

type GetMCPActivityRsp struct {
	Activities []MCPActivity `json:"activities"`
}

type MCPActivity struct {
	Time   int64  `json:"time"`  // Unix time of the last one
	Count  int    `json:"count"` // how often it was repeated
	Client string `json:"client"`
	Key    string `json:"key"`    // empty if the client was refused
	Tool   string `json:"tool"`   // empty if the client was refused
	Result string `json:"result"` // ok, failed or refused
}
