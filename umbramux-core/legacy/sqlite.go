package legacy

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/docker"
)

const sqliteExtractPython = `import sqlite3, json, sys
conn = sqlite3.connect(sys.argv[1])
conn.row_factory = sqlite3.Row
cur = conn.cursor()
tables = {r[0] for r in cur.execute("SELECT name FROM sqlite_master WHERE type='table'").fetchall()}
if 'inbounds' not in tables:
    print("[]")
    sys.exit(0)
rows = [dict(r) for r in cur.execute("SELECT * FROM inbounds").fetchall()]
out = []
for r in rows:
    if 'stream_settings' in r and 'streamSettings' not in r:
        r['streamSettings'] = r['stream_settings']
    out.append(r)
print(json.dumps(out))
`

func ImportSQLiteDB(ctx context.Context, runner docker.Runner, dockerBin, dbPath, defaultAddress string) (ImportResult, error) {
	absDB, err := filepath.Abs(dbPath)
	if err != nil {
		return ImportResult{}, err
	}
	info, err := os.Stat(absDB)
	if err != nil || info.IsDir() {
		return ImportResult{}, fmt.Errorf("sqlite database file not found: %s", absDB)
	}
	if runner == nil {
		runner = docker.ExecRunner{}
	}
	if dockerBin == "" {
		dockerBin = "docker"
	}

	rawJSON, method, err := dumpInboundsJSON(ctx, runner, dockerBin, absDB)
	if err != nil {
		return ImportResult{}, err
	}
	res, err := ImportLegacyInbounds("sqlite:"+method, rawJSON, defaultAddress)
	if err != nil {
		return ImportResult{}, err
	}
	return res, nil
}

func dumpInboundsJSON(ctx context.Context, runner docker.Runner, dockerBin, absDB string) (string, string, error) {

	if _, err := exec.LookPath("sqlite3"); err == nil {
		out, runErr := runner.Run(ctx, "", "sqlite3", "-json", absDB, "SELECT * FROM inbounds;")
		if runErr == nil && strings.HasPrefix(strings.TrimSpace(out), "[") {
			return normalizeSQLiteJSONKeys(out), "sqlite3", nil
		}
	}

	for _, py := range []string{"python3", "python"} {
		if _, err := exec.LookPath(py); err == nil {
			out, runErr := runner.Run(ctx, "", py, "-c", sqliteExtractPython, absDB)
			if runErr == nil && strings.HasPrefix(strings.TrimSpace(out), "[") {
				return strings.TrimSpace(out), py, nil
			}
		}
	}

	out, err := runner.Run(ctx, "", dockerBin,
		"run", "--rm",
		"-v", fmt.Sprintf("%s:/tmp/legacy.db:ro", absDB),
		"python:3.12-slim",
		"python3", "-c", sqliteExtractPython, "/tmp/legacy.db",
	)
	if err == nil && strings.HasPrefix(strings.TrimSpace(out), "[") {
		return strings.TrimSpace(out), "docker-python", nil
	}
	return "", "", fmt.Errorf("unable to extract SQLite inbounds (tried sqlite3, python3, and docker python:3.12-slim): %v (%s)", err, strings.TrimSpace(out))
}

func normalizeSQLiteJSONKeys(raw string) string {
	var rows []map[string]any
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return raw
	}
	for _, r := range rows {
		if ss, ok := r["stream_settings"]; ok {
			if _, exists := r["streamSettings"]; !exists {
				r["streamSettings"] = ss
			}
		}
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return raw
	}
	return string(b)
}
