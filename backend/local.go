package backend

import (
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/swalha1999/lazycron/cron"
	"github.com/swalha1999/lazycron/history"
	"github.com/swalha1999/lazycron/monitor"
	"github.com/swalha1999/lazycron/record"
	"github.com/swalha1999/lazycron/runner"
)

// LocalBackend wraps existing cron/history packages for localhost operations.
type LocalBackend struct{}

func NewLocalBackend() *LocalBackend {
	return &LocalBackend{}
}

func (b *LocalBackend) Name() string { return "local" }

func (b *LocalBackend) ReadJobs() ([]cron.Job, error) {
	output, err := cron.ReadCrontab()
	if err != nil {
		return nil, err
	}
	return cron.Parse(output), nil
}

func (b *LocalBackend) WriteJobs(jobs []cron.Job) error {
	return cron.WriteCrontab(jobs)
}

func (b *LocalBackend) readCrontab() (string, error) { return cron.ReadCrontab() }

func (b *LocalBackend) writeCrontab(content string) error { return cron.InstallCrontab(content) }

func (b *LocalBackend) LoadHistory() ([]history.Entry, error) {
	return history.LoadAll()
}

func (b *LocalBackend) DeleteHistory(filePath string) error {
	safe, err := ensureInsideDir(record.HistoryDir(), filePath)
	if err != nil {
		return err
	}
	return os.Remove(safe)
}

func (b *LocalBackend) EnsureRecordScript() error {
	return record.InstallRecord()
}

// GetTimezone returns the local timezone name and UTC offset in seconds.
func (b *LocalBackend) GetTimezone() (string, int, error) {
	now := time.Now()
	_, offset := now.Zone()
	tzName := now.Format("MST")
	return tzName, offset, nil
}

// GetRunningJobs returns all currently running lazycron jobs on the local system.
func (b *LocalBackend) GetRunningJobs() ([]monitor.RunningJob, error) {
	scriptsDir := cron.ScriptsDir()
	return monitor.GetRunningJobs(scriptsDir)
}

// KillJob kills a running job by PID on the local system.
func (b *LocalBackend) KillJob(pid int) error {
	return monitor.KillJob(pid)
}

func (b *LocalBackend) Close() error { return nil }

// CopyProjectFiles is a no-op locally — the project already lives where the
// user invoked lazycron from.
func (b *LocalBackend) CopyProjectFiles(localDir, remoteSubpath string, excludes []string) error {
	return nil
}

// CheckAgentDeps reports which of AgentDeps are not installed here.
func (b *LocalBackend) CheckAgentDeps() ([]string, error) {
	var missing []string
	for _, name := range AgentDeps {
		if !installedLocally(name) {
			missing = append(missing, name)
		}
	}
	return missing, nil
}

func installedLocally(name string) bool {
	if _, err := exec.LookPath(name); err == nil {
		return true
	}
	for _, dir := range agentDepDirs {
		info, err := os.Stat(filepath.Join(os.ExpandEnv(dir), name))
		if err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return true
		}
	}
	return false
}

// ProjectDir returns the current working directory — local jobs run in cwd.
func (b *LocalBackend) ProjectDir(projectName string) (string, error) {
	return os.Getwd()
}

func (b *LocalBackend) ExecJob(job cron.Job, req ExecRequest) (history.Entry, error) {
	return execLocally(b, runner.LocalPaths(), job, req)
}

func (b *LocalBackend) StartJob(job cron.Job, req ExecRequest) error {
	return startLocally(runner.LocalPaths(), job, req)
}

func (b *LocalBackend) ActiveRuns() ([]runner.Active, error) {
	return runner.LoadActive(runner.LocalPaths().Runs)
}

func (b *LocalBackend) Herdr() (*runner.HC, error) { return localHC() }

func (b *LocalBackend) InteractiveCommand(argv []string) (*exec.Cmd, error) {
	return localCommand(argv), nil
}

func (b *LocalBackend) KillProcessGroup(pgid int) error { return killGroup(pgid) }
