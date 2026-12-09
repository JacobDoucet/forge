package cmd

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/JacobDoucet/forge/templates"
)

const outputLockName = ".forge-output-lock"

type generatedTarget struct {
	name, dir string
	files     []templates.OutFile
}

type outputManifest struct {
	Version int               `json:"version"`
	Files   map[string]string `json:"files"`
}

type outputChange struct {
	Path     string `json:"path"`
	Before   string `json:"before,omitempty"`
	After    string `json:"after,omitempty"`
	Backup   string `json:"backup,omitempty"`
	Prepared string `json:"prepared,omitempty"`

	root string
	mode fs.FileMode
	data []byte
}

type outputJournal struct {
	CommitMarker string         `json:"commitMarker"`
	Changes      []outputChange `json:"changes"`
}

func reconcileGeneratedOutputs(targets []generatedTarget, diagnostics io.Writer) (err error) {
	roots := make(map[string]string)
	var coordinator string
	defer func() {
		var cleanupErr error
		for _, lock := range roots {
			if lock != coordinator {
				cleanupErr = errors.Join(cleanupErr, os.RemoveAll(lock))
			}
		}
		// Retain the commit marker until the other journals are gone.
		if cleanupErr == nil && coordinator != "" {
			cleanupErr = os.RemoveAll(coordinator)
		}
		err = errors.Join(err, cleanupErr)
	}()

	var changes, manifests []outputChange
	var notices []string
	desired := make(map[string]bool)
	for i := range targets {
		target := &targets[i]
		target.dir, err = prepareOutputRoot(target.dir)
		if err != nil {
			return err
		}
		for _, file := range target.files {
			_, full, err := target.outputPath(file.Path)
			if err != nil {
				return err
			}
			if desired[full] {
				return fmt.Errorf("multiple generated outputs target %q", full)
			}
			desired[full] = true
		}
	}
	for _, target := range targets {
		if _, locked := roots[target.dir]; !locked {
			lock := filepath.Join(target.dir, outputLockName)
			if err := os.Mkdir(lock, 0700); err != nil {
				if errors.Is(err, fs.ErrExist) {
					return fmt.Errorf("generation is active or was interrupted at %q. See generated output recovery in the CLI reference", lock)
				}
				return err
			}
			roots[target.dir] = lock
			if coordinator == "" {
				coordinator = lock
			}
		}
	}

	for _, target := range targets {
		files, manifest, messages, err := target.planOutputs(desired)
		if err != nil {
			return err
		}
		changes = append(changes, files...)
		if manifest != nil {
			manifests = append(manifests, *manifest)
		}
		notices = append(notices, messages...)
	}

	// Publish manifests only after every enabled target's files are reconciled.
	changes = append(changes, manifests...)
	marker := filepath.Join(coordinator, "committed")
	journals := make(map[string][]outputChange)
	planned := make(map[string]bool)
	for i := range changes {
		change := &changes[i]
		full := filepath.Join(change.root, filepath.FromSlash(change.Path))
		if planned[full] {
			return fmt.Errorf("multiple output changes target %q", full)
		}
		planned[full] = true
		if err := change.prepare(roots[change.root], i); err != nil {
			return err
		}
		journals[change.root] = append(journals[change.root], *change)
	}
	for root, journal := range journals {
		data, err := json.MarshalIndent(outputJournal{CommitMarker: marker, Changes: journal}, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(roots[root], "journal.json"), data, 0600); err != nil {
			return err
		}
	}
	applied, err := publishOutputChanges(changes, marker)
	if err != nil {
		if rollbackErr := rollbackOutputChanges(changes[:applied]); rollbackErr != nil {
			// Keep the journals and backups when rollback cannot finish.
			clear(roots)
			coordinator = ""
			return errors.Join(err, fmt.Errorf("restore generated outputs: %w", rollbackErr))
		}
		return err
	}

	for _, message := range notices {
		fmt.Fprintln(diagnostics, message)
	}
	return nil
}

func prepareOutputRoot(dir string) (string, error) {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(absolute, 0755); err != nil {
		return "", err
	}
	info, err := os.Lstat(absolute)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("generated output root %q is not a directory", absolute)
	}
	return absolute, nil
}

func (target generatedTarget) outputPath(filename string) (string, string, error) {
	full, err := filepath.Abs(filename)
	if err != nil {
		return "", "", err
	}
	relative, err := filepath.Rel(target.dir, full)
	if err != nil {
		return "", "", err
	}
	relative = filepath.ToSlash(relative)
	if err := validateManifestPath(target.name, relative); err != nil {
		return "", "", err
	}
	return relative, full, nil
}

func validateManifestPath(target, relative string) error {
	_, err := filepath.Localize(relative)
	if err != nil || relative == "." || strings.Contains(relative, `\`) {
		return fmt.Errorf("unsafe generated output path %q", relative)
	}
	for _, part := range strings.Split(relative, "/") {
		if strings.HasPrefix(part, ".") {
			return fmt.Errorf("unsafe hidden generated output path %q", relative)
		}
	}
	extension := path.Ext(relative)
	switch target {
	case "go":
		if extension == ".go" {
			return nil
		}
	case "typescript":
		if extension == ".ts" || extension == ".tsx" {
			return nil
		}
	case "kotlin":
		if extension == ".kt" {
			return nil
		}
	}
	return fmt.Errorf("unexpected %s generated output path %q", target, relative)
}

func (target generatedTarget) planOutputs(desired map[string]bool) ([]outputChange, *outputChange, []string, error) {
	manifestName := ".forge-" + target.name + "-outputs.json"
	previous, manifestMode, err := readOutput(target.dir, manifestName)
	if err != nil {
		return nil, nil, nil, err
	}
	var prior outputManifest
	if previous != nil {
		if err := parseOutputManifest(target.name, previous, &prior); err != nil {
			return nil, nil, nil, fmt.Errorf("invalid manifest %q: %w", filepath.Join(target.dir, manifestName), err)
		}
	}

	var changes []outputChange
	var notices []string
	next := outputManifest{Version: 1, Files: make(map[string]string, len(target.files))}
	if previous == nil {
		notices = append(notices, fmt.Sprintf("No %s ownership manifest in %s. Files outside the generated paths were retained.", target.name, target.dir))
	}
	for _, file := range target.files {
		relative, full, err := target.outputPath(file.Path)
		if err != nil {
			return nil, nil, nil, err
		}
		// Generators can emit empty files. Represent a desired empty file as
		// non-nil so it remains distinct from a deletion.
		data := file.Data
		if data == nil {
			data = []byte{}
		}
		current, mode, err := readOutput(target.dir, relative)
		if err != nil {
			return nil, nil, nil, err
		}
		hash := outputDigest(data)
		next.Files[relative] = hash
		currentDigest := outputDigest(current)
		if currentDigest == hash {
			continue
		}
		if current != nil && prior.Files[relative] != currentDigest {
			return nil, nil, nil, fmt.Errorf("preserving edited or unowned output %q. Generate into a clean directory to compare before replacing it", full)
		}
		changes = append(changes, outputChange{root: target.dir, Path: relative, Before: currentDigest, After: hash, mode: mode, data: data})
	}
	var obsolete []string
	for relative := range prior.Files {
		if _, retained := next.Files[relative]; !retained {
			obsolete = append(obsolete, relative)
		}
	}
	slices.Sort(obsolete)
	for _, relative := range obsolete {
		full := filepath.Join(target.dir, filepath.FromSlash(relative))
		if desired[full] {
			return nil, nil, nil, fmt.Errorf("generated output moved between target manifests: %q", full)
		}
		current, _, err := readOutput(target.dir, relative)
		if err != nil {
			return nil, nil, nil, err
		}
		if current == nil {
			continue
		}
		if outputDigest(current) != prior.Files[relative] {
			notices = append(notices, fmt.Sprintf("Preserved edited obsolete output %s.", full))
			continue
		}
		changes = append(changes, outputChange{root: target.dir, Path: relative, Before: prior.Files[relative]})
		notices = append(notices, fmt.Sprintf("Removed obsolete generated output %s.", full))
	}

	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return nil, nil, nil, err
	}
	data = append(data, '\n')
	if bytes.Equal(previous, data) {
		return changes, nil, notices, nil
	}
	return changes, &outputChange{
		root: target.dir, Path: manifestName, Before: outputDigest(previous), After: outputDigest(data), mode: manifestMode, data: data,
	}, notices, nil
}

func parseOutputManifest(target string, data []byte, manifest *outputManifest) error {
	if err := json.Unmarshal(data, manifest); err != nil {
		return err
	}
	if manifest.Version != 1 || manifest.Files == nil {
		return fmt.Errorf("unsupported version or missing file list")
	}
	for relative, hash := range manifest.Files {
		if err := validateManifestPath(target, relative); err != nil {
			return err
		}
		decoded, err := hex.DecodeString(hash)
		if err != nil || len(decoded) != sha256.Size || hash != strings.ToLower(hash) {
			return fmt.Errorf("invalid digest for %q", relative)
		}
	}
	return nil
}

// readOutput rejects links and non-regular files along the output path. A
// missing path returns nil so an empty file can still be owned and verified.
func readOutput(root, relative string) ([]byte, fs.FileMode, error) {
	current := root
	parts := strings.Split(relative, "/")
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, 0644, nil
		}
		if err != nil {
			return nil, 0, err
		}
		if i == len(parts)-1 && info.Mode().IsRegular() {
			data, err := os.ReadFile(current)
			return data, info.Mode().Perm(), err
		}
		if !info.IsDir() {
			return nil, 0, fmt.Errorf("unsafe generated output component %q", current)
		}
	}
	return nil, 0, fmt.Errorf("expected a regular output file at %q", current)
}

func outputDigest(data []byte) string {
	if data == nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (change *outputChange) prepare(lock string, index int) error {
	suffix := strconv.Itoa(index)
	if change.Before != "" {
		change.Backup = path.Join(outputLockName, "before-"+suffix)
	}
	if change.After == "" {
		return nil
	}
	filename := "after-" + suffix
	change.Prepared = path.Join(outputLockName, filename)
	return os.WriteFile(filepath.Join(lock, filename), change.data, change.mode)
}

func (change outputChange) apply() (bool, error) {
	current, _, err := readOutput(change.root, change.Path)
	if err != nil {
		return false, err
	}
	filename := filepath.Join(change.root, filepath.FromSlash(change.Path))
	if outputDigest(current) != change.Before {
		return false, fmt.Errorf("generated output changed during reconciliation: %q", filename)
	}
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		return false, err
	}
	if change.Before != "" {
		if err := os.Rename(filename, filepath.Join(change.root, filepath.FromSlash(change.Backup))); err != nil {
			return false, err
		}
	}
	if change.After == "" {
		return true, nil
	}
	err = os.Rename(filepath.Join(change.root, filepath.FromSlash(change.Prepared)), filename)
	return err == nil || change.Before != "", err
}

func publishOutputChanges(changes []outputChange, marker string) (int, error) {
	for i, change := range changes {
		changed, err := change.apply()
		if err != nil {
			if changed {
				return i + 1, err
			}
			return i, err
		}
	}
	if len(changes) > 0 {
		// Creating the marker commits all roots. Closing the empty file
		// does not add any state that recovery depends on.
		file, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return len(changes), err
		}
		_ = file.Close()
	}
	return len(changes), nil
}

func rollbackOutputChanges(applied []outputChange) (err error) {
	for i := len(applied) - 1; i >= 0; i-- {
		change := applied[i]
		filename := filepath.Join(change.root, filepath.FromSlash(change.Path))
		if change.Before != "" {
			err = errors.Join(err, os.Rename(filepath.Join(change.root, filepath.FromSlash(change.Backup)), filename))
		} else {
			err = errors.Join(err, os.Remove(filename))
		}
	}
	return err
}
