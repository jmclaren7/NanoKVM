package main

import (
	"log"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/certificate"
	"NanoKVM-Server/config"
	"NanoKVM-Server/service/application"
	mcpservice "NanoKVM-Server/service/mcp"
	"NanoKVM-Server/utils"
)

// secretFiles lists every file of the server that holds a password, a key or
// other credentials. The Wi-Fi files belong to the network service and the
// S30wifi script.
func secretFiles(conf *config.Config) []string {
	files := []string{
		config.FilePath(),                  // session secret, TURN credentials
		authn.AccountFile,                  // password hashes
		mcpservice.ConfigFile,              // API key
		application.UpdateServerConfigFile, // the URL can contain a login
		certificate.Device.Key,             // TLS key, also while HTTPS is off
		certificate.Owner.Key,              // the owner's TLS key
		conf.Cert.Key,
	}
	// Earlier releases logged keystrokes at debug level.
	if conf.Logger.File != "" && conf.Logger.File != "stdout" {
		files = append(files, conf.Logger.File)
	}
	return files
}

// restrictSecretFiles tightens files left readable by earlier releases. The
// server also has to start on a file system without permissions, so a failure
// is only logged.
func restrictSecretFiles(files []string) {
	for _, file := range files {
		if err := utils.RestrictToOwner(file); err != nil {
			log.Printf("failed to restrict access to %s: %s", file, err)
		}
	}
}
