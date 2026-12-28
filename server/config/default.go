package config

import "github.com/spf13/viper"

var defaultConfig = &Config{
	Proto: "http",
	Host:  "",
	Port: Port{
		Http:  80,
		Https: 443,
	},
	Cert: Cert{
		Crt: "server.crt",
		Key: "server.key",
	},
	Logger: Logger{
		Level: "info",
		File:  "stdout",
	},
	JWT: JWT{
		SecretKey:            "",
		RefreshTokenDuration: defaultTokenLifetime,
		IdleTimeout:          defaultIdleTimeout,
	},
	Stun: "stun.l.google.com:19302",
	Turn: Turn{
		TurnAddr: "",
		TurnUser: "",
		TurnCred: "",
	},
	Authentication: "enable",
	Security: Security{
		LoginLockoutDuration: defaultLoginLockout,
		LoginMaxFailures:     defaultLoginMaxFailures,
	},
	Terminal: Terminal{
		MaxSessions: DefaultMaxTerminalSessions,
	},
}

func checkDefaultValue() {
	if !viper.IsSet("terminal.maxSessions") || instance.Terminal.MaxSessions < MinTerminalSessions {
		instance.Terminal.MaxSessions = DefaultMaxTerminalSessions
	}
	instance.Terminal.MaxSessions = min(instance.Terminal.MaxSessions, TerminalSessionsCeiling)
	storeMaxTerminalSessions(instance.Terminal.MaxSessions)

	setJWTDefaults(&instance.JWT, viper.IsSet("jwt.idleTimeout"))

	if instance.Stun == "" {
		instance.Stun = "stun.l.google.com:19302"
	}

	if instance.Authentication == "" {
		instance.Authentication = "enable"
	}

	setSecurityDefaults(&instance.Security)

	instance.Hardware = getHardware()
}
