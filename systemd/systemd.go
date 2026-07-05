package systemd

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// DeployResult is returned after a successful deploy.
type DeployResult struct {
	Container string `json:"container"` // service name (for waiter compatibility)
	Image     string `json:"image"`     // binary path (for waiter compatibility)
	Port      int    `json:"port"`
}

// StatusResult represents the current state of a managed service.
type StatusResult struct {
	Container string `json:"container"` // service name
	State     string `json:"state"`
	Health    string `json:"health"`
	Image     string `json:"image"` // binary path
	Port      int    `json:"port"`
}

// Manager defines the interface for managing systemd services.
type Manager interface {
	Deploy(config *ServiceConfig) (*DeployResult, error)
	Stop(name string) error
	Start(name string) error
	Status(name string) (*StatusResult, error)
}

var (
	ExecCommand   = exec.Command
	OsWriteFile   = os.WriteFile
	OsGeteuid     = os.Geteuid
	OsMkdirAll    = os.MkdirAll
)

type manager struct {
	stateMgr StateManager
}

// New creates a new systemd manager.
func New() Manager {
	return &manager{
		stateMgr: NewStateManager(),
	}
}

// NewWithState creates a new systemd manager with a custom state manager (for testing).
func NewWithState(sm StateManager) Manager {
	return &manager{
		stateMgr: sm,
	}
}

// Deploy generates a .service file, installs it, and starts the service.
func (m *manager) Deploy(config *ServiceConfig) (*DeployResult, error) {
	if config.Name == "" {
		return nil, fmt.Errorf("service name is required")
	}
	if config.ExecStart == "" {
		return nil, fmt.Errorf("exec_start is required")
	}

	// Generate unit file content
	unitContent := GenerateServiceFile(config)

	// Determine unit file path
	unitDir := m.unitDir()
	if err := OsMkdirAll(unitDir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create unit directory: %w", err)
	}

	unitPath := filepath.Join(unitDir, config.Name+".service")
	if err := OsWriteFile(unitPath, []byte(unitContent), 0o644); err != nil {
		return nil, fmt.Errorf("failed to write unit file: %w", err)
	}

	// Reload systemd
	if err := m.systemctl("daemon-reload"); err != nil {
		return nil, fmt.Errorf("failed to daemon-reload: %w", err)
	}

	// Start the service
	if err := m.systemctl("start", config.Name+".service"); err != nil {
		return nil, fmt.Errorf("failed to start service: %w", err)
	}

	// Save state
	state := ServiceState{
		Name:      config.Name,
		ExecStart: config.ExecStart,
		Port:      config.Port,
		State:     "running",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	_ = m.stateMgr.Add(state)

	return &DeployResult{
		Container: config.Name,
		Image:     config.ExecStart,
		Port:      config.Port,
	}, nil
}

// Stop stops a systemd service.
func (m *manager) Stop(name string) error {
	if err := m.systemctl("stop", name+".service"); err != nil {
		return fmt.Errorf("failed to stop service %s: %w", name, err)
	}
	_ = m.stateMgr.UpdateState(name, "stopped")
	return nil
}

// Start starts a systemd service.
func (m *manager) Start(name string) error {
	if err := m.systemctl("start", name+".service"); err != nil {
		return fmt.Errorf("failed to start service %s: %w", name, err)
	}
	_ = m.stateMgr.UpdateState(name, "running")
	return nil
}

// Status returns the current status of a systemd service.
func (m *manager) Status(name string) (*StatusResult, error) {
	result := &StatusResult{
		Container: name,
	}

	// Get active state
	cmd := ExecCommand(m.systemctlBin(), m.systemctlArgs("is-active", name+".service")...)
	out, err := cmd.Output()
	state := strings.TrimSpace(string(out))
	if err != nil {
		// is-active returns non-zero for inactive/failed
		if state == "" {
			state = "unknown"
		}
	}

	switch state {
	case "active":
		result.State = "running"
	case "inactive":
		result.State = "stopped"
	case "failed":
		result.State = "failed"
	case "activating":
		result.State = "starting"
	default:
		result.State = state
	}

	// Health is not directly available for systemd services;
	// if the service is active we consider it healthy
	if result.State == "running" {
		result.Health = "healthy"
	} else {
		result.Health = ""
	}

	// Enrich from state manager
	if stored, err := m.stateMgr.Get(name); err == nil {
		result.Image = stored.ExecStart
		result.Port = stored.Port
		// Update stored state
		_ = m.stateMgr.UpdateState(name, result.State)
	}

	return result, nil
}

// systemctl runs a systemctl command with proper --user flag if non-root.
func (m *manager) systemctl(args ...string) error {
	fullArgs := m.systemctlArgs(args...)
	cmd := ExecCommand(m.systemctlBin(), fullArgs...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w", strings.TrimSpace(string(output)), err)
	}
	return nil
}

func (m *manager) systemctlBin() string {
	return "systemctl"
}

func (m *manager) systemctlArgs(args ...string) []string {
	if OsGeteuid() != 0 {
		return append([]string{"--user"}, args...)
	}
	return args
}

// unitDir returns the directory for service unit files.
func (m *manager) unitDir() string {
	if OsGeteuid() == 0 {
		return "/etc/systemd/system"
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "systemd", "user")
}

// OutputJSON writes a value as indented JSON to stdout.
func OutputJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// --- State persistence ---

// ServiceState represents the persisted state of a managed service.
type ServiceState struct {
	Name      string `json:"name"`
	ExecStart string `json:"exec_start"`
	Port      int    `json:"port"`
	State     string `json:"state"`
	CreatedAt string `json:"created_at"`
}

// StateManager defines the interface for managing service state persistence.
type StateManager interface {
	LoadAll() ([]ServiceState, error)
	Get(name string) (*ServiceState, error)
	Add(state ServiceState) error
	UpdateState(name string, state string) error
	Remove(name string) error
}

type stateManager struct {
	statePath string
	mu        sync.Mutex
}

// NewStateManager creates a new state manager with the default state file path.
func NewStateManager() StateManager {
	return &stateManager{
		statePath: defaultStatePath(),
	}
}

// NewStateManagerWithPath creates a new state manager with a custom state file path.
func NewStateManagerWithPath(path string) StateManager {
	return &stateManager{
		statePath: path,
	}
}

func defaultStatePath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "waiter", "systemd", "services.json")
}

// LoadAll reads all service states from the state file.
func (s *stateManager) LoadAll() ([]ServiceState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

// Get retrieves a single service state by name.
func (s *stateManager) Get(name string) (*ServiceState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	states, err := s.load()
	if err != nil {
		return nil, err
	}

	for i := range states {
		if states[i].Name == name {
			return &states[i], nil
		}
	}

	return nil, fmt.Errorf("service %q not found in state", name)
}

// Add appends a new service state entry.
func (s *stateManager) Add(state ServiceState) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	states, err := s.load()
	if err != nil {
		return err
	}

	// Update if exists, otherwise add
	for i := range states {
		if states[i].Name == state.Name {
			states[i] = state
			return s.save(states)
		}
	}

	states = append(states, state)
	return s.save(states)
}

// UpdateState updates the state field of a service.
func (s *stateManager) UpdateState(name string, newState string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	states, err := s.load()
	if err != nil {
		return err
	}

	for i := range states {
		if states[i].Name == name {
			states[i].State = newState
			return s.save(states)
		}
	}

	return fmt.Errorf("service %q not found in state", name)
}

// Remove deletes a service state entry by name.
func (s *stateManager) Remove(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	states, err := s.load()
	if err != nil {
		return err
	}

	filtered := make([]ServiceState, 0, len(states))
	found := false
	for _, state := range states {
		if state.Name == name {
			found = true
			continue
		}
		filtered = append(filtered, state)
	}

	if !found {
		return fmt.Errorf("service %q not found in state", name)
	}

	return s.save(filtered)
}

func (s *stateManager) load() ([]ServiceState, error) {
	data, err := os.ReadFile(s.statePath)
	if err != nil {
		if os.IsNotExist(err) {
			return []ServiceState{}, nil
		}
		return nil, fmt.Errorf("failed to read state file: %w", err)
	}

	if len(data) == 0 {
		return []ServiceState{}, nil
	}

	var states []ServiceState
	if err := json.Unmarshal(data, &states); err != nil {
		return nil, fmt.Errorf("failed to parse state file: %w", err)
	}

	return states, nil
}

func (s *stateManager) save(states []ServiceState) error {
	dir := filepath.Dir(s.statePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create state directory: %w", err)
	}

	data, err := json.MarshalIndent(states, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal state: %w", err)
	}

	if err := os.WriteFile(s.statePath, data, 0o644); err != nil {
		return fmt.Errorf("failed to write state file: %w", err)
	}

	return nil
}
