package radpack

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
)

type ModelEvidence struct {
	OriginStatus string   `json:"originStatus"`
	Stage        string   `json:"stage"`
	Provider     string   `json:"provider,omitempty"`
	Warnings     []string `json:"warnings"`
}

type modelOrigin struct {
	GeneratedAt   string `json:"generatedAt"`
	SourceCommit  string `json:"sourceCommit"`
	RadiusVersion string `json:"radiusVersion"`
	AppBicepHash  string `json:"appBicepHash"`
	Stage         string `json:"stage"`
	Provider      string `json:"provider"`
}

func parseModelOrigin(data []byte) (modelOrigin, error) {
	var origin modelOrigin
	if err := uniqueJSON(json.NewDecoder(bytes.NewReader(data))); err != nil {
		return origin, fmt.Errorf("invalid origin record; contents withheld")
	}
	// Radius owns this extensible sidecar. Read exact keys, without Go's
	// case-insensitive struct aliases, and tolerate unrelated Radius fields.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil || fields == nil {
		return origin, fmt.Errorf("invalid origin record; contents withheld")
	}
	for name, target := range map[string]*string{
		"generatedAt": &origin.GeneratedAt, "sourceCommit": &origin.SourceCommit,
		"radiusVersion": &origin.RadiusVersion, "appBicepHash": &origin.AppBicepHash,
		"stage": &origin.Stage, "provider": &origin.Provider,
	} {
		if raw, ok := fields[name]; ok {
			if err := json.Unmarshal(raw, target); err != nil {
				return origin, fmt.Errorf("invalid origin record; contents withheld")
			}
		}
	}
	return origin, nil
}

// Match Radius normalizeAppBicep / JavaScript trimEnd, only for origin evidence.
// Manifest, receipt, and handoff fingerprints must keep hashing exact bytes.
func radiusModelHash(data []byte) string {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = regexp.MustCompile(`[ \t]+([\r\n\x{2028}\x{2029}]|$)`).ReplaceAllString(text, "$1")
	text = strings.TrimRight(text, "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff")
	return "sha256:" + hash([]byte(text))
}

func assessModelEvidence(m Manifest, assets map[string][]byte) ModelEvidence {
	evidence := ModelEvidence{OriginStatus: "not-recorded", Stage: "unknown", Warnings: []string{}}
	originPath := path.Join(path.Dir(m.Application), "app.origin.json")
	included := false
	for _, file := range m.Files {
		if file.Path == originPath && file.After != nil {
			included = true
			break
		}
	}
	if !included {
		evidence.Warnings = append(evidence.Warnings, "No origin record is included; the model stage is unknown.")
		return evidence
	}
	model, modelAvailable := assets[m.Application]
	raw, originAvailable := assets[originPath]
	if !modelAvailable || !originAvailable {
		evidence.OriginStatus = "not-inspected"
		evidence.Warnings = append(evidence.Warnings, "The model or origin contents are unavailable. Inspect a verified installed checkout; file fingerprints alone do not establish a model stage.")
		return evidence
	}
	origin, err := parseModelOrigin(raw)
	if err != nil || strings.TrimSpace(origin.GeneratedAt) == "" || !commitPattern.MatchString(origin.SourceCommit) ||
		!strings.HasPrefix(origin.AppBicepHash, "sha256:") || !hashPattern.MatchString(strings.TrimPrefix(origin.AppBicepHash, "sha256:")) {
		evidence.OriginStatus = "invalid-origin"
		evidence.Warnings = append(evidence.Warnings, "The origin record is unusable; its stage and provider claims were ignored (contents withheld).")
		return evidence
	}
	if origin.AppBicepHash != radiusModelHash(model) {
		evidence.OriginStatus = "model-hash-mismatch"
		evidence.Warnings = append(evidence.Warnings, "The origin record does not match the model; its stage and provider claims were ignored.")
		return evidence
	}
	evidence.OriginStatus = "model-hash-matches"
	switch origin.Stage {
	case "model", "plan", "complete":
		evidence.Stage = origin.Stage
	default:
		evidence.Warnings = append(evidence.Warnings, "The origin record has no recognized stage; legacy or unknown stages do not establish completion.")
		return evidence
	}
	if origin.Provider != "" && match(`^[a-z][a-z0-9-]{0,62}$`, origin.Provider) {
		evidence.Provider = origin.Provider
	} else if origin.Provider != "" {
		evidence.Warnings = append(evidence.Warnings, "The recorded provider is unusable (contents withheld).")
	}
	if evidence.Stage == "model" {
		evidence.Warnings = append(evidence.Warnings, "Only the Model-stage check is recorded. Later-stage content or a previous provider may remain; this is not provider-planning or deployment evidence.")
	} else if evidence.Provider == "" {
		evidence.Warnings = append(evidence.Warnings, "No usable provider is recorded; do not infer target compatibility.")
	}
	evidence.Warnings = append(evidence.Warnings, "Origin claims are not independently verified. Source freshness, supporting type/configuration changes, compilation, runtime wiring, and deployment are not established by this model hash.")
	return evidence
}
