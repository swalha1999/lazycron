package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// --- LoadEntry ---

func TestLoadEntry(t *testing.T) {
	dir := t.TempDir()
	data := `{"job_name":"test-job","timestamp":"2025-06-15T10:30:00Z","output":"hello","success":true}`
	path := filepath.Join(dir, "entry.json")
	os.WriteFile(path, []byte(data), 0o644)

	entry, err := LoadEntry(path)
	if err != nil {
		t.Fatalf("LoadEntry error: %v", err)
	}

	if entry.JobName != "test-job" {
		t.Errorf("JobName = %q, want %q", entry.JobName, "test-job")
	}
	if entry.Timestamp != "2025-06-15T10:30:00Z" {
		t.Errorf("Timestamp = %q, want %q", entry.Timestamp, "2025-06-15T10:30:00Z")
	}
	if entry.Output != "hello" {
		t.Errorf("Output = %q, want %q", entry.Output, "hello")
	}
	if entry.Success == nil || *entry.Success != true {
		t.Errorf("Success = %v, want true", entry.Success)
	}
	if entry.FilePath != path {
		t.Errorf("FilePath = %q, want %q", entry.FilePath, path)
	}
}

func TestLoadEntry_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.json")
	os.WriteFile(path, []byte("not json"), 0o644)

	_, err := LoadEntry(path)
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestLoadEntry_NonexistentFile(t *testing.T) {
	_, err := LoadEntry("/nonexistent/path/file.json")
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
}

func TestLoadEntry_NullSuccess(t *testing.T) {
	dir := t.TempDir()
	data := `{"job_name":"test","timestamp":"2025-01-01T00:00:00Z","output":""}`
	path := filepath.Join(dir, "entry.json")
	os.WriteFile(path, []byte(data), 0o644)

	entry, err := LoadEntry(path)
	if err != nil {
		t.Fatalf("LoadEntry error: %v", err)
	}
	if entry.Success != nil {
		t.Errorf("Success should be nil when omitted, got %v", *entry.Success)
	}
}

// --- LoadAll ---

func TestLoadAll_SortsDescending(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	histDir := filepath.Join(home, ".lazycron", "history")
	os.MkdirAll(histDir, 0o755)

	entries := []struct {
		filename  string
		timestamp string
	}{
		{"2025-06-15T10-00-00_job-a.json", "2025-06-15T10:00:00Z"},
		{"2025-06-15T12-00-00_job-b.json", "2025-06-15T12:00:00Z"},
		{"2025-06-15T08-00-00_job-c.json", "2025-06-15T08:00:00Z"},
	}

	for _, e := range entries {
		data, _ := json.Marshal(map[string]interface{}{
			"job_name":  "test",
			"timestamp": e.timestamp,
			"output":    "",
			"success":   true,
		})
		os.WriteFile(filepath.Join(histDir, e.filename), data, 0o644)
	}

	result, err := LoadAll()
	if err != nil {
		t.Fatalf("LoadAll error: %v", err)
	}
	if len(result) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(result))
	}

	// Should be sorted descending by timestamp
	if result[0].Timestamp != "2025-06-15T12:00:00Z" {
		t.Errorf("first entry timestamp = %q, want newest", result[0].Timestamp)
	}
	if result[2].Timestamp != "2025-06-15T08:00:00Z" {
		t.Errorf("last entry timestamp = %q, want oldest", result[2].Timestamp)
	}
}

func TestLoadAll_EmptyDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	histDir := filepath.Join(home, ".lazycron", "history")
	os.MkdirAll(histDir, 0o755)

	result, err := LoadAll()
	if err != nil {
		t.Fatalf("LoadAll error: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected 0 entries, got %d", len(result))
	}
}

func TestLoadAll_SkipsInvalidFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	histDir := filepath.Join(home, ".lazycron", "history")
	os.MkdirAll(histDir, 0o755)

	// Valid entry
	validData, _ := json.Marshal(map[string]interface{}{
		"job_name":  "valid",
		"timestamp": "2025-06-15T10:00:00Z",
		"output":    "ok",
		"success":   true,
	})
	os.WriteFile(filepath.Join(histDir, "valid.json"), validData, 0o644)

	// Invalid entry
	os.WriteFile(filepath.Join(histDir, "invalid.json"), []byte("not json"), 0o644)

	result, err := LoadAll()
	if err != nil {
		t.Fatalf("LoadAll error: %v", err)
	}
	if len(result) != 1 {
		t.Errorf("expected 1 valid entry, got %d", len(result))
	}
	if result[0].JobName != "valid" {
		t.Errorf("JobName = %q, want %q", result[0].JobName, "valid")
	}
}

// --- WriteEntry ---

func TestWriteEntry(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	err := WriteEntry("abc12345", "my-job", "hello output", true)
	if err != nil {
		t.Fatalf("WriteEntry error: %v", err)
	}

	histDir := filepath.Join(home, ".lazycron", "history")
	files, err := filepath.Glob(filepath.Join(histDir, "*.json"))
	if err != nil {
		t.Fatalf("glob error: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}

	entry, err := LoadEntry(files[0])
	if err != nil {
		t.Fatalf("LoadEntry error: %v", err)
	}

	if entry.JobName != "my-job" {
		t.Errorf("JobName = %q, want %q", entry.JobName, "my-job")
	}
	if entry.Output != "hello output" {
		t.Errorf("Output = %q, want %q", entry.Output, "hello output")
	}
	if entry.Success == nil || *entry.Success != true {
		t.Errorf("Success = %v, want true", entry.Success)
	}
	if entry.Timestamp == "" {
		t.Error("Timestamp is empty")
	}
}

func TestWriteEntry_Failure(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	err := WriteEntry("def67890", "fail-job", "error msg", false)
	if err != nil {
		t.Fatalf("WriteEntry error: %v", err)
	}

	histDir := filepath.Join(home, ".lazycron", "history")
	files, _ := filepath.Glob(filepath.Join(histDir, "*.json"))
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}

	entry, _ := LoadEntry(files[0])
	if entry.Success == nil || *entry.Success != false {
		t.Errorf("Success = %v, want false", entry.Success)
	}
}

func TestWriteEntry_UsesIDForFilename(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	err := WriteEntry("aabb1122", "path/to/job name", "output", true)
	if err != nil {
		t.Fatalf("WriteEntry error: %v", err)
	}

	histDir := filepath.Join(home, ".lazycron", "history")
	files, _ := filepath.Glob(filepath.Join(histDir, "*.json"))
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}

	filename := filepath.Base(files[0])
	// Filename should contain the job ID, not the sanitized name
	if !strings.Contains(filename, "aabb1122") {
		t.Errorf("filename %q should contain job ID 'aabb1122'", filename)
	}
}

func TestWriteEntry_CreatesDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	histDir := filepath.Join(home, ".lazycron", "history")
	if _, err := os.Stat(histDir); !os.IsNotExist(err) {
		t.Fatal("history dir should not exist yet")
	}

	err := WriteEntry("ccdd3344", "test", "output", true)
	if err != nil {
		t.Fatalf("WriteEntry error: %v", err)
	}

	if _, err := os.Stat(histDir); os.IsNotExist(err) {
		t.Error("WriteEntry should create history dir")
	}
}

func TestLegacyControlCharacters(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "legacy.json")
	const name = "build\b\f"
	const output = "λ: \"\\\x1b[31mfailed\x1b[0m\n"
	data := []byte("{\n  \"job_name\": \"build\b\f\",\n  \"output\": \"λ: \\\"\\\\\x1b[31mfailed\x1b[0m\\n\",\n  \"success\": false\n}\n")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := LoadAllFrom(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("LoadAllFrom = %v, %v", entries, err)
	}
	// RemoteBackend passes the bytes it read directly to ParseEntry.
	remote, err := ParseEntry("/remote/history/legacy.json", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []Entry{entries[0], remote} {
		if e.JobName != name || e.Output != output || e.RunID != "legacy" || e.Success == nil || *e.Success {
			t.Errorf("recovered entry = %+v", e)
		}
	}
}

func TestParseEntryRejectsMalformedHistory(t *testing.T) {
	for _, s := range []string{"{\x1b\"output\":\"x\"}", "{\"output\":\"\x1b\"", "{\"output\":42}"} {
		if _, err := ParseEntry("broken.json", []byte(s)); err == nil {
			t.Errorf("accepted malformed entry %q", s)
		}
	}
}
