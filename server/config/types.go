package config

type Config struct {
	Proto          string   `yaml:"proto"`
	Host           string   `yaml:"host"`
	Port           Port     `yaml:"port"`
	Cert           Cert     `yaml:"cert"`
	Logger         Logger   `yaml:"logger"`
	Authentication string   `yaml:"authentication"`
	JWT            JWT      `yaml:"jwt"`
	Stun           string   `yaml:"stun"`
	Turn           Turn     `yaml:"turn"`
	Security       Security `yaml:"security"`
	Terminal       Terminal `yaml:"terminal"`
	Download       Download `yaml:"download"`

	Hardware Hardware `yaml:"-"`
}

type Terminal struct {
	MaxSessions int `yaml:"maxSessions"`
}

type Download struct {
	// AllowPrivateNetworks lets an image be downloaded from a private address,
	// such as a NAS on the same network.
	AllowPrivateNetworks bool `yaml:"allowPrivateNetworks"`
}

type Logger struct {
	Level string `yaml:"level"`
	File  string `yaml:"file"`
}

type Port struct {
	Http  int `yaml:"http"`
	Https int `yaml:"https"`
}

type Cert struct {
	Crt string `yaml:"crt"`
	Key string `yaml:"key"`
}

type JWT struct {
	SecretKey            string `yaml:"secretKey"`
	RefreshTokenDuration uint64 `yaml:"refreshTokenDuration"`
	IdleTimeout          int64  `yaml:"idleTimeout"`
	// Has no effect: logout always revokes. Older files still contain it.
	RevokeTokensOnLogout bool `yaml:"revokeTokensOnLogout,omitempty"`
}

type Turn struct {
	TurnAddr string `yaml:"turnAddr"`
	TurnUser string `yaml:"turnUser"`
	TurnCred string `yaml:"turnCred"`
}

type Security struct {
	LoginLockoutDuration int `yaml:"loginLockoutDuration"`
	LoginMaxFailures     int `yaml:"loginMaxFailures"`

	AllowedHosts []string `yaml:"allowedHosts"`

	// FrameAncestors are the origins whose pages may show the web UI in a frame.
	FrameAncestors []string `yaml:"frameAncestors"`
}

type Hardware struct {
	Version      HWVersion `yaml:"-"`
	GPIOReset    string    `yaml:"-"`
	GPIOPower    string    `yaml:"-"`
	GPIOPowerLED string    `yaml:"-"`
	GPIOHDDLed   string    `yaml:"-"`
}
