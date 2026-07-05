package systemd

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeExecCommand returns a mock exec.Command that invokes TestHelperProcess.
func fakeExecCommand(exitCode int, stdout string) func(string, ...string) *exec.Cmd {
	return func(name string, args ...string) *exec.Cmd {
		if stdout != "" {
			return exec.Command("echo", stdout)
		}
		if exitCode != 0 {
			return exec.Command("false")
		}
		return exec.Command("true")
	}
}

func TestManager_Deploy_Success(t *testing.T) {
	origCmd := ExecCommand
	origWriteFile := OsWriteFile
	origGeteuid := OsGeteuid
	origMkdirAll := OsMkdirAll
	defer func() {
		ExecCommand = origCmd
		OsWriteFile = origWriteFile
		OsGeteuid = origGeteuid
		OsMkdirAll = origMkdirAll
	}()

	ExecCommand = fakeExecCommand(0, "")
	OsGeteuid = func() int { return 1000 } // non-root

	tmpDir := t.TempDir()
	var writtenPath string
	var writtenContent []byte

	OsMkdirAll = func(path string, perm os.FileMode) error {
		return os.MkdirAll(path, perm)
	}
	OsWriteFile = func(name string, data []byte, perm os.FileMode) error {
		writtenPath = name
		writtenContent = data
		// Write to tmpDir instead
		return os.WriteFile(filepath.Join(tmpDir, filepath.Base(name)), data, perm)
	}

	statePath := filepath.Join(tmpDir, "state.json")
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	config := &ServiceConfig{
		Name:      "myapp",
		ExecStart: "/opt/myapp/bin/myapp serve --port 8080",
		Port:      8080,
		User:      "appuser",
	}

	result, err := mgr.Deploy(config)
	require.NoError(t, err)
	assert.Equal(t, "myapp", result.Container)
	assert.Equal(t, "/opt/myapp/bin/myapp serve --port 8080", result.Image)
	assert.Equal(t, 8080, result.Port)

	// Verify unit file was written
	assert.Contains(t, writtenPath, "myapp.service")
	assert.Contains(t, string(writtenContent), "ExecStart=/opt/myapp/bin/myapp serve --port 8080")
	assert.Contains(t, string(writtenContent), "User=appuser")
}

func TestManager_Deploy_MissingName(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	_, err := mgr.Deploy(&ServiceConfig{ExecStart: "/bin/test"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "service name is required")
}

func TestManager_Deploy_MissingExecStart(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	_, err := mgr.Deploy(&ServiceConfig{Name: "test"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "exec_start is required")
}

func TestManager_Deploy_RootPath(t *testing.T) {
	origCmd := ExecCommand
	origWriteFile := OsWriteFile
	origGeteuid := OsGeteuid
	origMkdirAll := OsMkdirAll
	defer func() {
		ExecCommand = origCmd
		OsWriteFile = origWriteFile
		OsGeteuid = origGeteuid
		OsMkdirAll = origMkdirAll
	}()

	ExecCommand = fakeExecCommand(0, "")
	OsGeteuid = func() int { return 0 } // root

	var writtenPath string
	OsMkdirAll = func(path string, perm os.FileMode) error { return nil }
	OsWriteFile = func(name string, data []byte, perm os.FileMode) error {
		writtenPath = name
		return nil
	}

	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	_, err := mgr.Deploy(&ServiceConfig{Name: "myapp", ExecStart: "/opt/myapp/bin/myapp"})
	require.NoError(t, err)
	assert.Contains(t, writtenPath, "/etc/systemd/system/myapp.service")
}

func TestManager_Stop_Success(t *testing.T) {
	origCmd := ExecCommand
	origGeteuid := OsGeteuid
	defer func() {
		ExecCommand = origCmd
		OsGeteuid = origGeteuid
	}()

	ExecCommand = fakeExecCommand(0, "")
	OsGeteuid = func() int { return 1000 }

	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	err := mgr.Stop("myapp")
	assert.NoError(t, err)
}

func TestManager_Start_Success(t *testing.T) {
	origCmd := ExecCommand
	origGeteuid := OsGeteuid
	defer func() {
		ExecCommand = origCmd
		OsGeteuid = origGeteuid
	}()

	ExecCommand = fakeExecCommand(0, "")
	OsGeteuid = func() int { return 1000 }

	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	err := mgr.Start("myapp")
	assert.NoError(t, err)
}

func TestManager_Status_Running(t *testing.T) {
	origCmd := ExecCommand
	origGeteuid := OsGeteuid
	defer func() {
		ExecCommand = origCmd
		OsGeteuid = origGeteuid
	}()

	ExecCommand = fakeExecCommand(0, "active")
	OsGeteuid = func() int { return 1000 }

	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	// Seed state
	require.NoError(t, sm.Add(ServiceState{
		Name:      "myapp",
		ExecStart: "/opt/myapp/bin/myapp",
		Port:      8080,
		State:     "running",
	}))

	mgr := NewWithState(sm)
	result, err := mgr.Status("myapp")
	require.NoError(t, err)
	assert.Equal(t, "myapp", result.Container)
	assert.Equal(t, "running", result.State)
	assert.Equal(t, "healthy", result.Health)
	assert.Equal(t, "/opt/myapp/bin/myapp", result.Image)
	assert.Equal(t, 8080, result.Port)
}

func TestManager_Status_Inactive(t *testing.T) {
	origCmd := ExecCommand
	origGeteuid := OsGeteuid
	defer func() {
		ExecCommand = origCmd
		OsGeteuid = origGeteuid
	}()

	ExecCommand = fakeExecCommand(0, "inactive")
	OsGeteuid = func() int { return 1000 }

	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	result, err := mgr.Status("myapp")
	require.NoError(t, err)
	assert.Equal(t, "stopped", result.State)
	assert.Equal(t, "", result.Health)
}

// --- State Manager Tests ---

func tempStatePath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "state.json")
}

func TestStateManager_LoadAll_Empty(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))
	states, err := sm.LoadAll()
	require.NoError(t, err)
	assert.Empty(t, states)
}

func TestStateManager_Add_Success(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))
	state := ServiceState{Name: "test", ExecStart: "/bin/test", Port: 8080, State: "running"}
	require.NoError(t, sm.Add(state))

	states, err := sm.LoadAll()
	require.NoError(t, err)
	assert.Len(t, states, 1)
	assert.Equal(t, "test", states[0].Name)
}

func TestStateManager_Add_UpdateExisting(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))
	require.NoError(t, sm.Add(ServiceState{Name: "test", ExecStart: "/bin/v1", State: "running"}))
	require.NoError(t, sm.Add(ServiceState{Name: "test", ExecStart: "/bin/v2", State: "running"}))

	states, err := sm.LoadAll()
	require.NoError(t, err)
	assert.Len(t, states, 1)
	assert.Equal(t, "/bin/v2", states[0].ExecStart)
}

func TestStateManager_Get_Success(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))
	require.NoError(t, sm.Add(ServiceState{Name: "test", ExecStart: "/bin/test", Port: 9090}))

	got, err := sm.Get("test")
	require.NoError(t, err)
	assert.Equal(t, "test", got.Name)
	assert.Equal(t, 9090, got.Port)
}

func TestStateManager_Get_NotFound(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))
	_, err := sm.Get("nonexistent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestStateManager_UpdateState_Success(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))
	require.NoError(t, sm.Add(ServiceState{Name: "test", State: "running"}))
	require.NoError(t, sm.UpdateState("test", "stopped"))

	got, err := sm.Get("test")
	require.NoError(t, err)
	assert.Equal(t, "stopped", got.State)
}

func TestStateManager_UpdateState_NotFound(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))
	err := sm.UpdateState("nonexistent", "running")
	assert.Error(t, err)
}

func TestStateManager_Remove_Success(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))
	require.NoError(t, sm.Add(ServiceState{Name: "test", State: "running"}))
	require.NoError(t, sm.Remove("test"))

	states, err := sm.LoadAll()
	require.NoError(t, err)
	assert.Empty(t, states)
}

func TestStateManager_Remove_NotFound(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))
	err := sm.Remove("nonexistent")
	assert.Error(t, err)
}

func TestStateManager_CorruptFile(t *testing.T) {
	path := tempStatePath(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("not json"), 0o644))

	sm := NewStateManagerWithPath(path)
	_, err := sm.LoadAll()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse state file")
}

func TestStateManager_MultipleServices(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	svcs := []ServiceState{
		{Name: "api", ExecStart: "/opt/api", Port: 8080, State: "running"},
		{Name: "worker", ExecStart: "/opt/worker", Port: 0, State: "running"},
		{Name: "scheduler", ExecStart: "/opt/sched", Port: 0, State: "running"},
	}
	for _, s := range svcs {
		require.NoError(t, sm.Add(s))
	}

	states, err := sm.LoadAll()
	require.NoError(t, err)
	assert.Len(t, states, 3)

	require.NoError(t, sm.Remove("worker"))
	states, err = sm.LoadAll()
	require.NoError(t, err)
	assert.Len(t, states, 2)
}
