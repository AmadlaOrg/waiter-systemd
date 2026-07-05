package systemd

import (
	"fmt"
	"strings"
)

// ServiceConfig holds the configuration for generating a systemd service unit.
type ServiceConfig struct {
	Name             string            `json:"name" yaml:"name"`
	ExecStart        string            `json:"exec_start" yaml:"exec_start"`
	WorkingDirectory string            `json:"working_directory" yaml:"working_directory"`
	User             string            `json:"user" yaml:"user"`
	Group            string            `json:"group" yaml:"group"`
	Environment      map[string]string `json:"environment" yaml:"environment"`
	Port             int               `json:"port" yaml:"port"`
	Restart          string            `json:"restart" yaml:"restart"`
	RestartSec       int               `json:"restart_sec" yaml:"restart_sec"`
	Description      string            `json:"description" yaml:"description"`
	After            string            `json:"after" yaml:"after"`
	Type             string            `json:"type" yaml:"type"` // simple, exec, forking, oneshot, notify
	PIDFile          string            `json:"pid_file" yaml:"pid_file"`
	ExecStartPre     string            `json:"exec_start_pre" yaml:"exec_start_pre"`
	ExecStartPost    string            `json:"exec_start_post" yaml:"exec_start_post"`
	ExecStop         string            `json:"exec_stop" yaml:"exec_stop"`
	LimitNOFILE      int               `json:"limit_nofile" yaml:"limit_nofile"`
	MemoryMax        string            `json:"memory_max" yaml:"memory_max"`
	CPUQuota         string            `json:"cpu_quota" yaml:"cpu_quota"`
}

// GenerateServiceFile produces a systemd .service unit file from the config.
func GenerateServiceFile(config *ServiceConfig) string {
	var b strings.Builder

	// [Unit]
	b.WriteString("[Unit]\n")
	desc := config.Description
	if desc == "" {
		desc = fmt.Sprintf("%s service", config.Name)
	}
	b.WriteString(fmt.Sprintf("Description=%s\n", desc))
	after := config.After
	if after == "" {
		after = "network.target"
	}
	b.WriteString(fmt.Sprintf("After=%s\n", after))

	// [Service]
	b.WriteString("\n[Service]\n")
	svcType := config.Type
	if svcType == "" {
		svcType = "simple"
	}
	b.WriteString(fmt.Sprintf("Type=%s\n", svcType))

	if config.ExecStartPre != "" {
		b.WriteString(fmt.Sprintf("ExecStartPre=%s\n", config.ExecStartPre))
	}

	if config.ExecStart != "" {
		b.WriteString(fmt.Sprintf("ExecStart=%s\n", config.ExecStart))
	}

	if config.ExecStartPost != "" {
		b.WriteString(fmt.Sprintf("ExecStartPost=%s\n", config.ExecStartPost))
	}

	if config.ExecStop != "" {
		b.WriteString(fmt.Sprintf("ExecStop=%s\n", config.ExecStop))
	}

	if config.WorkingDirectory != "" {
		b.WriteString(fmt.Sprintf("WorkingDirectory=%s\n", config.WorkingDirectory))
	}

	if config.User != "" {
		b.WriteString(fmt.Sprintf("User=%s\n", config.User))
	}

	if config.Group != "" {
		b.WriteString(fmt.Sprintf("Group=%s\n", config.Group))
	}

	if config.PIDFile != "" {
		b.WriteString(fmt.Sprintf("PIDFile=%s\n", config.PIDFile))
	}

	restart := config.Restart
	if restart == "" {
		restart = "always"
	}
	b.WriteString(fmt.Sprintf("Restart=%s\n", restart))

	restartSec := config.RestartSec
	if restartSec <= 0 {
		restartSec = 5
	}
	b.WriteString(fmt.Sprintf("RestartSec=%d\n", restartSec))

	// Environment
	for k, v := range config.Environment {
		b.WriteString(fmt.Sprintf("Environment=%s=%s\n", k, v))
	}

	// Resource limits
	if config.LimitNOFILE > 0 {
		b.WriteString(fmt.Sprintf("LimitNOFILE=%d\n", config.LimitNOFILE))
	}

	if config.MemoryMax != "" {
		b.WriteString(fmt.Sprintf("MemoryMax=%s\n", config.MemoryMax))
	}

	if config.CPUQuota != "" {
		b.WriteString(fmt.Sprintf("CPUQuota=%s\n", config.CPUQuota))
	}

	// [Install]
	b.WriteString("\n[Install]\n")
	b.WriteString("WantedBy=multi-user.target\n")

	return b.String()
}
