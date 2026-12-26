// Package capabilityindex validates and queries published capability metadata.
package capabilityindex

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

//go:embed snapshot.json
var published []byte

const maxSnapshotBytes = 8 << 20

type Snapshot struct {
	Version     int       `json:"snapshot_version"`
	Release     string    `json:"release"`
	Publisher   string    `json:"publisher"`
	GeneratedAt time.Time `json:"generated_at"`
	Entries     []Entry   `json:"entries"`
}

type Entry struct {
	Digest     string          `json:"manifest_digest"`
	Trust      string          `json:"trust"`
	Revoked    bool            `json:"revoked"`
	Manifest   json.RawMessage `json:"manifest"`
	Descriptor Descriptor      `json:"-"`
}

type Descriptor struct {
	Version      int      `json:"manifest_version"`
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Release      string   `json:"release"`
	Kind         string   `json:"kind"`
	Description  string   `json:"description"`
	Capabilities []string `json:"capabilities"`
	Inputs       []Port   `json:"inputs"`
	Outputs      []Port   `json:"outputs"`
}

type Port struct {
	Schema     string          `json:"schema"`
	Transport  string          `json:"transport"`
	Framing    string          `json:"framing"`
	Digest     string          `json:"schema_digest"`
	Definition json.RawMessage `json:"schema_definition"`
}

func Digest(data []byte) string {
	return fmt.Sprintf("sha256:%x", sha256.Sum256(data))
}

func canonical(data []byte) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if value == nil {
		return nil, fmt.Errorf("expected JSON object")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing JSON")
	}
	return json.Marshal(value)
}

// Load reads the bundled release or an explicitly pinned local publication.
// Manifest and schema digests are validated before returning any entries.
func Load(path, pin string) (Snapshot, string, error) {
	data := published
	if path != "" {
		if pin == "" {
			return Snapshot{}, "", fmt.Errorf("--snapshot requires --snapshot-digest")
		}
		info, err := os.Stat(path)
		if err != nil {
			return Snapshot{}, "", err
		}
		if !info.Mode().IsRegular() {
			return Snapshot{}, "", fmt.Errorf("snapshot must be a regular file")
		}
		file, err := os.Open(path)
		if err != nil {
			return Snapshot{}, "", err
		}
		defer file.Close()
		info, err = file.Stat()
		if err != nil {
			return Snapshot{}, "", err
		}
		if !info.Mode().IsRegular() {
			return Snapshot{}, "", fmt.Errorf("snapshot must be a regular file")
		}
		data, err = io.ReadAll(io.LimitReader(file, maxSnapshotBytes+1))
		if err != nil {
			return Snapshot{}, "", err
		}
		if len(data) > maxSnapshotBytes {
			return Snapshot{}, "", fmt.Errorf("snapshot exceeds metadata size limit")
		}
	}
	digest := Digest(data)
	if pin != "" && digest != pin {
		return Snapshot{}, "", fmt.Errorf("snapshot digest mismatch")
	}
	snapshot, err := decode(data)
	return snapshot, digest, err
}

func decode(data []byte) (Snapshot, error) {
	var snapshot Snapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return snapshot, err
	}
	if snapshot.Version != 1 || snapshot.Release == "" || snapshot.Publisher == "" || snapshot.GeneratedAt.IsZero() {
		return snapshot, fmt.Errorf("invalid capability snapshot header")
	}
	keys := make(map[[2]string]bool)
	schemas := make(map[string]string)
	for i := range snapshot.Entries {
		entry := &snapshot.Entries[i]
		// A digest proves content consistency. It cannot prove a trust claim.
		if entry.Trust != "unverified" {
			return snapshot, fmt.Errorf("unsupported manifest trust claim")
		}
		data, err := canonical(entry.Manifest)
		if err != nil || Digest(data) != entry.Digest {
			return snapshot, fmt.Errorf("entry %d manifest digest mismatch", i)
		}
		entry.Manifest = data
		item := &entry.Descriptor
		if err := json.Unmarshal(data, item); err != nil {
			return snapshot, err
		}
		if item.Version != 2 || item.ID == "" || item.Release == "" || item.Name == "" || item.Kind == "" {
			return snapshot, fmt.Errorf("invalid v2 manifest in entry %d", i)
		}
		key := [2]string{item.ID, item.Release}
		if keys[key] {
			return snapshot, fmt.Errorf("duplicate manifest for %s release %s", item.ID, item.Release)
		}
		keys[key] = true
		for _, port := range append(slices.Clone(item.Inputs), item.Outputs...) {
			if port.Schema == "" || port.Transport == "" || port.Framing == "" {
				return snapshot, fmt.Errorf("incomplete port in %s", item.ID)
			}
			if port.Digest == "" && len(port.Definition) == 0 {
				if port.Transport == "binary_xdr" {
					continue
				}
				return snapshot, fmt.Errorf("missing schema digest for %s", port.Schema)
			}
			definition, err := canonical(port.Definition)
			if err != nil || Digest(definition) != port.Digest {
				return snapshot, fmt.Errorf("schema digest mismatch for %s", port.Schema)
			}
			if previous := schemas[port.Schema]; previous != "" && previous != port.Digest {
				return snapshot, fmt.Errorf("conflicting definitions for %s", port.Schema)
			}
			schemas[port.Schema] = port.Digest
		}
	}
	slices.SortFunc(snapshot.Entries, func(a, b Entry) int {
		if byID := strings.Compare(a.Descriptor.ID, b.Descriptor.ID); byID != 0 {
			return byID
		}
		return strings.Compare(a.Descriptor.Release, b.Descriptor.Release)
	})
	return snapshot, nil
}

func (s Snapshot) Search(query, kind string) []Entry {
	results := []Entry{}
	terms := strings.Fields(strings.ToLower(query))
	for _, entry := range s.Entries {
		descriptor := entry.Descriptor
		if entry.Revoked || kind != "" && kind != descriptor.Kind {
			continue
		}
		text := strings.ToLower(strings.Join([]string{
			descriptor.ID, descriptor.Name, descriptor.Kind, descriptor.Description, strings.Join(descriptor.Capabilities, " "),
		}, " "))
		if slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(text, term) }) {
			continue
		}
		results = append(results, entry)
	}
	query = strings.ToLower(strings.TrimSpace(query))
	slices.SortStableFunc(results, func(a, b Entry) int {
		exact := func(d Descriptor) bool {
			return strings.ToLower(d.ID) == query || strings.ToLower(d.Name) == query
		}
		if exact(a.Descriptor) == exact(b.Descriptor) {
			return 0
		}
		if exact(a.Descriptor) {
			return -1
		}
		return 1
	})
	return results
}

func (s Snapshot) Find(name, release string) (Entry, error) {
	var ids, names []Entry
	for _, entry := range s.Entries {
		d := entry.Descriptor
		if entry.Revoked || release != "" && d.Release != release {
			continue
		}
		if d.ID == name {
			ids = append(ids, entry)
		}
		if d.Name == name {
			names = append(names, entry)
		}
	}
	if len(ids) == 0 {
		ids = names
	}
	switch len(ids) {
	case 0:
		return Entry{}, fmt.Errorf("metadata unavailable for %q", name)
	case 1:
		return ids[0], nil
	default:
		candidates := make([]string, 0, len(ids))
		for _, entry := range ids {
			candidates = append(candidates, entry.Descriptor.ID+"@"+entry.Descriptor.Release)
		}
		return Entry{}, fmt.Errorf("ambiguous metadata for %q (%s); select ID and release", name, strings.Join(candidates, ", "))
	}
}

func (s Snapshot) Schema(id string) (Port, error) {
	for _, entry := range s.Entries {
		if entry.Revoked {
			continue
		}
		for _, p := range append(slices.Clone(entry.Descriptor.Inputs), entry.Descriptor.Outputs...) {
			if p.Schema == id && p.Digest != "" {
				return p, nil
			}
		}
	}
	return Port{}, fmt.Errorf("schema definition unavailable for %q", id)
}

// Consumers returns declared adjacent matches. Optional effects, identity,
// semantic requirements and deployed binaries still need independent checks.
func (s Snapshot) Consumers(producer Entry) []Entry {
	matches := []Entry{}
	for _, candidate := range s.Search("", "") {
		if candidate.Digest == producer.Digest {
			continue
		}
		match := slices.ContainsFunc(producer.Descriptor.Outputs, func(out Port) bool {
			return slices.ContainsFunc(candidate.Descriptor.Inputs, func(in Port) bool {
				return out.Schema == in.Schema && out.Digest == in.Digest &&
					out.Transport == in.Transport && out.Framing == in.Framing
			})
		})
		if match {
			matches = append(matches, candidate)
		}
	}
	return matches
}
