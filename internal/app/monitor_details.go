package app

import (
	"errors"
	"strings"
	"sync"
	"time"
)

// GetMonitorReport only accepts predefined, read-only diagnostics.
func (a *AppService) GetMonitorReport(connectionID, source, period, severity string) (string, error) {
	command := map[string]string{
		"gpu":      "nvidia-smi --query-gpu=name,utilization.gpu,memory.used,memory.total,temperature.gpu --format=csv",
		"services": "LC_ALL=C systemctl list-units --type=service --all --no-pager --no-legend --plain --full",
		"syslog":   "tail -n 300 /var/log/syslog",
		"messages": "tail -n 300 /var/log/messages",
		"auth":     "tail -n 300 /var/log/auth.log",
		"kernel":   "tail -n 300 /var/log/kern.log",
		"apt":      "tail -n 300 /var/log/apt/history.log",
	}[source]
	if source == "journal" {
		when, ok := map[string]string{"hour": "--since '1 hour ago'", "today": "--since today", "boot": "-b"}[period]
		level, valid := map[string]string{"all": "", "warning": "-p warning", "error": "-p err"}[severity]
		if !ok || !valid {
			return "", errors.New("invalid log filter")
		}
		command = "journalctl --no-pager -q -n 300 -o short-iso " + when + " " + level
	}
	if command == "" {
		return "", errors.New("invalid report")
	}
	return a.sshManager.ExecOnConnectionWithTimeout(connectionID, command, 8*time.Second)
}

// GetMonitorDetails reads a fixed set of Linux diagnostics without elevating privileges.
func (a *AppService) GetMonitorDetails(connectionID string) map[string]string {
	commands := map[string]string{
		"system":     "uname -srmo",
		"interfaces": "ip -brief address",
		"logins":     "logs=$(journalctl --no-pager -q -u ssh.service -u sshd.service -n 5000 -o short-iso) || exit $?; printf '%s\\n' \"$logs\" | awk '/sshd(\\[[0-9]+\\])?: Accepted /' | tail -n 30",
		"history":    "case \"${SHELL##*/}\" in bash) f=\"$HOME/.bash_history\" ;; zsh) f=\"$HOME/.zsh_history\" ;; *) exit 1 ;; esac; [ -r \"$f\" ] && tail -c 16384 -- \"$f\" | tail -n 30",
		"firewall":   "nft list ruleset || iptables-save",
	}
	result := make(map[string]string)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for key, command := range commands {
		wg.Add(1)
		go func() {
			defer wg.Done()
			output, err := a.sshManager.ExecOnConnectionWithTimeout(connectionID, command, 5*time.Second)
			if err != nil {
				return
			}
			mu.Lock()
			result[key] = strings.TrimSpace(output)
			mu.Unlock()
		}()
	}
	wg.Wait()
	return result
}
