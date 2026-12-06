package dotenv

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Load reads .env from the working directory (or walking upwards) and sets
// environment variables that are not already set in the process environment.
// If no .env file is found, Load returns nil.
func Load() error {
	path, err := findEnvFile()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return LoadFile(path)
}

// LoadFile reads the specified .env file and sets variables that are not already present.
func LoadFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer f.Close()

	pairs, err := Parse(f)
	if err != nil {
		return err
	}

	for k, v := range pairs {
		if _, exists := os.LookupEnv(k); !exists {
			if err := os.Setenv(k, v); err != nil {
				return err
			}
		}
	}
	return nil
}

// Parse parses key-value pairs from an io.Reader formatted in dotenv syntax.
func Parse(r io.Reader) (map[string]string, error) {
	pairs := make(map[string]string)
	scanner := bufio.NewScanner(r)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Support `export KEY=VAL`
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}

		key, val, ok := parseLine(line)
		if !ok || key == "" {
			continue
		}
		pairs[key] = val
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return pairs, nil
}

func parseLine(line string) (string, string, bool) {
	idx := strings.Index(line, "=")
	if idx == -1 {
		return "", "", false
	}

	key := strings.TrimSpace(line[:idx])
	val := strings.TrimSpace(line[idx+1:])

	// Strip surrounding double quotes or single quotes
	if len(val) >= 2 {
		if val[0] == '"' && val[len(val)-1] == '"' {
			val = val[1 : len(val)-1]
			val = strings.ReplaceAll(val, `\n`, "\n")
			val = strings.ReplaceAll(val, `\r`, "\r")
			val = strings.ReplaceAll(val, `\t`, "\t")
			val = strings.ReplaceAll(val, `\"`, `"`)
			val = strings.ReplaceAll(val, `\\`, `\`)
			return key, val, true
		}
		if val[0] == '\'' && val[len(val)-1] == '\'' {
			val = val[1 : len(val)-1]
			return key, val, true
		}
	}

	// If unquoted, strip trailing inline comments
	if commentIdx := strings.Index(val, " #"); commentIdx != -1 {
		val = strings.TrimSpace(val[:commentIdx])
	}

	return key, val, true
}

func findEnvFile() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		target := filepath.Join(dir, ".env")
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			return target, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", os.ErrNotExist
}
