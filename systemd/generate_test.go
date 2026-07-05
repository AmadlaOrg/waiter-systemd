package systemd

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGenerateServiceFile_Basic(t *testing.T) {
	config := &ServiceConfig{
		Name:      "myapp",
		ExecStart: "/usr/local/bin/myapp serve",
	}

	output := GenerateServiceFile(config)

	assert.Contains(t, output, "[Unit]")
	assert.Contains(t, output, "Description=myapp service")
	assert.Contains(t, output, "After=network.target")
	assert.Contains(t, output, "[Service]")
	assert.Contains(t, output, "Type=simple")
	assert.Contains(t, output, "ExecStart=/usr/local/bin/myapp serve")
	assert.Contains(t, output, "Restart=always")
	assert.Contains(t, output, "RestartSec=5")
	assert.Contains(t, output, "[Install]")
	assert.Contains(t, output, "WantedBy=multi-user.target")
}

func TestGenerateServiceFile_WithDescription(t *testing.T) {
	config := &ServiceConfig{
		Name:        "api",
		ExecStart:   "/opt/api/bin/api",
		Description: "API Backend Service",
		After:       "network.target postgresql.service",
	}

	output := GenerateServiceFile(config)

	assert.Contains(t, output, "Description=API Backend Service")
	assert.Contains(t, output, "After=network.target postgresql.service")
}

func TestGenerateServiceFile_WithUserAndGroup(t *testing.T) {
	config := &ServiceConfig{
		Name:             "worker",
		ExecStart:        "/opt/worker/bin/worker",
		User:             "appuser",
		Group:            "appgroup",
		WorkingDirectory: "/opt/worker",
	}

	output := GenerateServiceFile(config)

	assert.Contains(t, output, "User=appuser")
	assert.Contains(t, output, "Group=appgroup")
	assert.Contains(t, output, "WorkingDirectory=/opt/worker")
}

func TestGenerateServiceFile_WithEnvironment(t *testing.T) {
	config := &ServiceConfig{
		Name:      "api",
		ExecStart: "/opt/api/bin/api",
		Environment: map[string]string{
			"PORT":     "8080",
			"LOG_LEVEL": "info",
		},
	}

	output := GenerateServiceFile(config)

	assert.Contains(t, output, "Environment=PORT=8080")
	assert.Contains(t, output, "Environment=LOG_LEVEL=info")
}

func TestGenerateServiceFile_WithResources(t *testing.T) {
	config := &ServiceConfig{
		Name:        "api",
		ExecStart:   "/opt/api/bin/api",
		LimitNOFILE: 65536,
		MemoryMax:   "512M",
		CPUQuota:    "200%",
	}

	output := GenerateServiceFile(config)

	assert.Contains(t, output, "LimitNOFILE=65536")
	assert.Contains(t, output, "MemoryMax=512M")
	assert.Contains(t, output, "CPUQuota=200%")
}

func TestGenerateServiceFile_ForkingType(t *testing.T) {
	config := &ServiceConfig{
		Name:      "legacy",
		ExecStart: "/opt/legacy/bin/legacy",
		Type:      "forking",
		PIDFile:   "/var/run/legacy.pid",
		ExecStop:  "/opt/legacy/bin/legacy stop",
	}

	output := GenerateServiceFile(config)

	assert.Contains(t, output, "Type=forking")
	assert.Contains(t, output, "PIDFile=/var/run/legacy.pid")
	assert.Contains(t, output, "ExecStop=/opt/legacy/bin/legacy stop")
}

func TestGenerateServiceFile_WithExecHooks(t *testing.T) {
	config := &ServiceConfig{
		Name:          "api",
		ExecStart:     "/opt/api/bin/api",
		ExecStartPre:  "/opt/api/bin/api migrate",
		ExecStartPost: "/usr/bin/curl -s localhost:8080/health",
	}

	output := GenerateServiceFile(config)

	assert.Contains(t, output, "ExecStartPre=/opt/api/bin/api migrate")
	assert.Contains(t, output, "ExecStartPost=/usr/bin/curl -s localhost:8080/health")
	// ExecStartPre should appear before ExecStart
	preLine := strings.Index(output, "ExecStartPre=")
	startLine := strings.Index(output, "ExecStart=/opt/api")
	assert.Less(t, preLine, startLine)
}

func TestGenerateServiceFile_CustomRestart(t *testing.T) {
	config := &ServiceConfig{
		Name:       "worker",
		ExecStart:  "/opt/worker/bin/worker",
		Restart:    "on-failure",
		RestartSec: 10,
	}

	output := GenerateServiceFile(config)

	assert.Contains(t, output, "Restart=on-failure")
	assert.Contains(t, output, "RestartSec=10")
}
