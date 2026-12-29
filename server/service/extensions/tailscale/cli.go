package tailscale

import (
	"NanoKVM-Server/utils"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	ScriptPath       = "/etc/init.d/S98tailscaled"
	ScriptBackupPath = "/kvmapp/system/init.d/S98tailscaled"

	statusTimeout = 20 * time.Second
)

type Cli struct{}

type TsStatus struct {
	Version      string `json:"Version"` // of the running daemon
	BackendState string `json:"BackendState"`

	Self struct {
		HostName     string   `json:"HostName"`
		TailscaleIPs []string `json:"TailscaleIPs"`
	} `json:"Self"`

	CurrentTailnet struct {
		Name string `json:"Name"`
	} `json:"CurrentTailnet"`
}

func NewCli() *Cli {
	return &Cli{}
}

// Enabled reports whether the service starts at boot, which it does unless it was
// stopped on the settings page.
func (c *Cli) Enabled() bool {
	_, err := os.Stat(ScriptPath)
	return err == nil
}

func (c *Cli) Start() error {
	for _, filePath := range []string{TailscalePath, TailscaledPath} {
		if err := utils.EnsurePermission(filePath, 0o100); err != nil {
			return err
		}
	}

	return installAndRunScript("start")
}

func (c *Cli) Restart() error {
	return installAndRunScript("restart")
}

func installAndRunScript(action string) error {
	cancelLogin()

	if err := exec.Command("cp", "-f", ScriptBackupPath, ScriptPath).Run(); err != nil {
		return err
	}

	return exec.Command(ScriptPath, action).Run()
}

func (c *Cli) Stop() error {
	cancelLogin()

	err := exec.Command(ScriptPath, "stop").Run()
	if err != nil {
		return err
	}

	return os.Remove(ScriptPath)
}

func (c *Cli) Up() error {
	// Without a timeout it waits forever when the device has to sign in first.
	return exec.Command("tailscale", "up", "--accept-dns=false", "--timeout=10m").Run()
}

func (c *Cli) Down() error {
	return exec.Command("tailscale", "down").Run()
}

func (c *Cli) Status() (*TsStatus, error) {
	ctx, cancel := context.WithTimeout(context.Background(), statusTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tailscale", "status", "--json")

	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, err
	}

	// output is not in standard json format
	if outputStr := string(output); !strings.HasPrefix(outputStr, "{") {
		index := strings.Index(outputStr, "{")
		if index == -1 {
			return nil, errors.New("unknown output")
		}

		output = []byte(outputStr[index:])
	}

	var status TsStatus
	err = json.Unmarshal(output, &status)
	if err != nil {
		return nil, err
	}

	return &status, nil
}

// Login returns the URL to sign in with. While a login is waiting, every call
// returns the URL of that one.
func (c *Cli) Login() (string, error) {
	login, err := joinLogin()
	if err != nil {
		return "", err
	}

	<-login.ready
	return login.url, login.err
}

func (c *Cli) Logout() error {
	cancelLogin()

	return exec.Command("tailscale", "logout").Run()
}
