package pid

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/logger"
)

const pidFileName = ".picoclaw.pid"

// TransportIPC identifies a gateway serving over local IPC.
const TransportIPC = "ipc"

var errInvalidPidFile = errors.New("invalid pid file")

// PidFileData is the JSON structure stored in the PID file.
type PidFileData struct {
	PID       int    `json:"pid"`
	Token     string `json:"token"`
	Version   string `json:"version"`
	Transport string `json:"transport,omitempty"`
	Port      int    `json:"port,omitempty"`
	Host      string `json:"host,omitempty"`
}

var pidMu sync.Mutex

// pidFilePath returns the absolute path for the PID file given the home directory.
func pidFilePath(homePath string) string {
	return filepath.Join(homePath, pidFileName)
}

// generateToken creates a cryptographically random 32-character hex token.
func generateToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// Fallback to something pseudo-random if crypto/rand fails
		return fmt.Sprintf("%032x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// WritePidFile creates (or overwrites) the PID file atomically.
// It returns an error if another gateway instance appears to be running
// (a valid PID file exists with a live process).
func WritePidFile(homePath, host string, port int) (*PidFileData, error) {
	return writePidFile(homePath, PidFileData{Host: host, Port: port})
}

// WriteIPCPidFile publishes the identity of a gateway that has claimed its IPC listener.
func WriteIPCPidFile(homePath string) (*PidFileData, error) {
	return writePidFile(homePath, PidFileData{Transport: TransportIPC})
}

func writePidFile(homePath string, next PidFileData) (*PidFileData, error) {
	pidMu.Lock()
	defer pidMu.Unlock()

	pidPath := pidFilePath(homePath)

	// Check for existing PID file → singleton enforcement.
	if data, err := readPidFileUnlocked(pidPath); err == nil {
		// An older gateway may use TCP and an independently named executable.
		// Keep any live PID file during IPC migration, even when its owner
		// cannot be identified from the executable name.
		if next.Transport == TransportIPC && isProcessRunning(data.PID) &&
			(data.PID != 1 || isPicoclawProcess(data.PID)) {
			return nil, fmt.Errorf("gateway PID file belongs to a live process (PID: %d, version: %s)", data.PID, data.Version)
		}
		if os.Getpid() != data.PID {
			logger.Infof("found pid file (PID: %d, version: %s)", data.PID, data.Version)
			// PID 1 is typically init/systemd on the host or the entrypoint
			// inside a container. When a container stops and leaves behind a
			// PID file on a shared volume, the host's PID 1 (init) would
			// pass the isProcessRunning check, blocking new gateway starts.
			// Treat recorded PID 1 as always stale.
			if data.PID != 1 && isProcessRunning(data.PID) {
				// Verify the process is actually a picoclaw instance.
				// If the PID was reused by an unrelated process
				// (e.g. systemd-resolved after a kill -9), treat
				// the PID file as stale and proceed with startup.
				if isPicoclawProcess(data.PID) {
					return nil, fmt.Errorf("gateway is already running (PID: %d, version: %s)", data.PID, data.Version)
				}
				logger.Warnf("found pid file (PID: %d) but process is not picoclaw", data.PID)
			}
			logger.Warnf("replacing stale pid file for PID %d: %s", data.PID, pidPath)
		}
	} else if !os.IsNotExist(err) && !errors.Is(err, errInvalidPidFile) {
		return nil, fmt.Errorf("failed to read existing pid file: %w", err)
	}

	next.PID = os.Getpid()
	next.Version = config.GetVersion()
	next.Token = generateToken()

	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal pid file: %w", err)
	}

	// Ensure parent directory exists.
	dir := filepath.Dir(pidPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create pid directory: %w", err)
	}

	// Write atomically via temp file + rename.
	tmp, err := os.CreateTemp(dir, pidFileName+".*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temporary pid file: %w", err)
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(raw)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return nil, fmt.Errorf("failed to write pid file: %w", err)
	}
	if err := os.Rename(tmp.Name(), pidPath); err != nil {
		return nil, fmt.Errorf("failed to rename pid file: %w", err)
	}
	logger.Debugf("wrote pid file: %s success", pidPath)

	return &next, nil
}

// ReadPidFileWithCheck reads the PID file and additionally checks if
// the recorded process is still alive. Returns nil if the file is
// missing, unreadable, or the process has exited. Readers leave stale files
// for the next gateway owner to replace.
func ReadPidFileWithCheck(homePath string) *PidFileData {
	pidMu.Lock()
	defer pidMu.Unlock()

	pidPath := pidFilePath(homePath)
	data, err := readPidFileUnlocked(pidPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		if errors.Is(err, errInvalidPidFile) {
			logger.Debugf("invalid pid file: %s (%v)", pidPath, err)
			return nil
		}
		logger.Debugf("failed to read pid file: %s", err)
		return nil
	}

	// Treat PID 1 as stale when we are not PID 1 ourselves (container
	// leftover on a shared volume — host PID 1 is init, not gateway).
	if data.PID == 1 && os.Getpid() != 1 && (data.Transport != TransportIPC || !isPicoclawProcess(data.PID)) {
		logger.Debugf("stale container PID 1: %s", pidPath)
		return nil
	}

	if !isProcessRunning(data.PID) {
		logger.Debugf("process not running: %s", pidPath)
		return nil
	}

	return data
}

// RemovePidFile deletes the PID file (e.g. on graceful shutdown).
func RemovePidFile(homePath string) {
	pidMu.Lock()
	defer pidMu.Unlock()

	pidPath := pidFilePath(homePath)
	// Only remove if the PID matches our own process (avoid deleting
	// a file that belongs to a newer gateway instance).
	if data, err := readPidFileUnlocked(pidPath); err == nil {
		if data.PID != os.Getpid() {
			return
		}
	}

	logger.Infof("remove pid file: %s", pidPath)
	os.Remove(pidPath)
}

// RemovePidFileIfPID deletes the PID file only when the recorded PID matches
// expectedPID. It returns true when the file is removed successfully.
func RemovePidFileIfPID(homePath string, expectedPID int) bool {
	return removePidFileIf(homePath, expectedPID, func(*PidFileData) bool { return true })
}

// RemovePidFileIfMatch removes the record only if its PID and token both match.
func RemovePidFileIfMatch(homePath string, expectedPID int, expectedToken string) bool {
	if expectedToken == "" {
		return false
	}
	return removePidFileIf(homePath, expectedPID, func(data *PidFileData) bool { return data.Token == expectedToken })
}

func removePidFileIf(homePath string, expectedPID int, match func(*PidFileData) bool) bool {
	if expectedPID <= 0 {
		return false
	}

	pidMu.Lock()
	defer pidMu.Unlock()

	pidPath := pidFilePath(homePath)
	data, err := readPidFileUnlocked(pidPath)
	if err != nil {
		return false
	}
	if data.PID != expectedPID || !match(data) {
		return false
	}
	if err := os.Remove(pidPath); err != nil {
		return false
	}
	return true
}

// readPidFileUnlocked reads the PID file without acquiring the lock.
// Caller must hold pidMu.
func readPidFileUnlocked(pidPath string) (*PidFileData, error) {
	raw, err := os.ReadFile(pidPath)
	if err != nil {
		return nil, err
	}

	var data PidFileData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("%w: %v", errInvalidPidFile, err)
	}

	// Validate PID is a positive integer.
	if data.PID <= 0 {
		return nil, fmt.Errorf("%w: pid=%d", errInvalidPidFile, data.PID)
	}

	return &data, nil
}
