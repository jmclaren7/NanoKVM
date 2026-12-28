package config

const (
	defaultLoginLockout     = 300 // seconds
	defaultLoginMaxFailures = 5
)

// Earlier releases wrote a lockout of 0 into every configuration file, so 0
// does not mean that the owner turned the limit off. A negative value does, in
// this and in earlier releases.
func setSecurityDefaults(security *Security) {
	if security.LoginLockoutDuration == 0 {
		security.LoginLockoutDuration = defaultLoginLockout
	}
	if security.LoginMaxFailures <= 0 {
		security.LoginMaxFailures = defaultLoginMaxFailures
	}
}
