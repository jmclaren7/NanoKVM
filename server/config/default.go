package config

import "github.com/spf13/viper"

var defaultConfig = &Config{
	// A new device gets "https", see protoWithoutFile.
	Proto: "http",
	Host:  "",
	Port: Port{
		Http:  80,
		Https: 443,
	},
	Cert: Cert{
		Crt: "/etc/kvm/server.crt",
		Key: "/etc/kvm/server.key",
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
	// Off, because STUN makes the device and the browser contact an outside
	// server. Not left empty: upstream firmware reads that as its own default.
	Stun: "disable",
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
		instance.Stun = defaultConfig.Stun
	}

	if instance.Authentication == "" {
		instance.Authentication = "enable"
	}

	setSecurityDefaults(&instance.Security)

	instance.Hardware = getHardware()
}
