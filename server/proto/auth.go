package proto

type LoginReq struct {
	Username string `validate:"required"`
	Password string `validate:"required"`
}

// LoginThrottledRsp comes with a login that was refused without checking the
// password.
type LoginThrottledRsp struct {
	RetryAfter int `json:"retryAfter"` // seconds
}

type GetAccountRsp struct {
	Username    string   `json:"username"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
	// MustChangePassword is set while the server refuses this account every
	// route except the ones that change its password.
	MustChangePassword bool `json:"mustChangePassword"`
}

type ChangePasswordReq struct {
	CurrentPassword string `json:"currentPassword"`
	Password        string `json:"password" validate:"required"`
}

type IsPasswordUpdatedRsp struct {
	IsUpdated bool `json:"isUpdated"`
}

type UserInfo struct {
	Username      string   `json:"username"`
	Role          string   `json:"role"`
	Enabled       bool     `json:"enabled"`
	Permissions   []string `json:"permissions"`
	SystemAccount bool     `json:"systemAccount,omitempty"`
}

type ListPermissionsRsp struct {
	Permissions []PermissionInfo `json:"permissions"`
}

// PermissionInfo describes one grantable permission: the group it belongs to,
// how far it reaches, and the grants it implies. The client renders the editor
// from this catalog instead of keeping its own copy of the model.
type PermissionInfo struct {
	ID      string   `json:"id"`
	Group   string   `json:"group"`
	Risk    string   `json:"risk"`
	Implies []string `json:"implies,omitempty"`
}

type ListUsersRsp struct {
	Users []UserInfo `json:"users"`
}

type CreateUserReq struct {
	Username    string   `json:"username" validate:"required"`
	Password    string   `json:"password" validate:"required"`
	Role        string   `json:"role" validate:"required"`
	Permissions []string `json:"permissions"`
}

type UpdateUserReq struct {
	Role        *string   `json:"role"`
	Enabled     *bool     `json:"enabled"`
	Permissions *[]string `json:"permissions"`
	// RevokeMcpKeys asks to revoke the MCP API keys that the account created when
	// this change takes the mcp grant away. The administrator decides: a key keeps
	// working without the grant, which may be intended for a client that others use.
	RevokeMcpKeys bool `json:"revokeMcpKeys"`
}

// UpdateUserRsp says how many MCP API keys the change revoked.
type UpdateUserRsp struct {
	McpKeysRevoked int `json:"mcpKeysRevoked"`
}
