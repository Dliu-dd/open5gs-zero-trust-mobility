package policy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Request struct {
	SourceType     string `json:"source_type"`
	SourceInstance string `json:"source_instance"`
	TargetType     string `json:"target_type"`
	TargetInstance string `json:"target_instance,omitempty"`
	Operation      string `json:"operation,omitempty"`
	Service        string `json:"service"`
	Method         string `json:"method"`
	Path           string `json:"path"`
}

type Decision struct {
	Allow         bool    `json:"allow"`
	Reason        string  `json:"reason"`
	PolicyID      *string `json:"policy_id"`
	PolicyVersion int     `json:"policy_version"`
}

func (d Decision) MatchedID() string {
	if d.PolicyID == nil {
		return ""
	}
	return *d.PolicyID
}

func (r Request) Valid() bool {
	return r.SourceType != "" && r.SourceInstance != "" && r.TargetType != "" && r.Service != "" && r.Method != "" && r.Path != ""
}

type Rule struct {
	ID             string  `json:"id"`
	SourceType     string  `json:"source_type"`
	SourceInstance *string `json:"source_instance"`
	TargetType     string  `json:"target_type"`
	TargetInstance *string `json:"target_instance"`
	Service        string  `json:"service"`
	Operation      *string `json:"operation"`
	Method         string  `json:"method"`
	Path           string  `json:"path"`
	Effect         string  `json:"effect"`
	Priority       int     `json:"priority"`
	Enabled        bool    `json:"enabled"`
}

// Decode persisted rules and API input with identical defaults and validation.
func (r *Rule) UnmarshalJSON(data []byte) error {
	type plain Rule
	var v plain
	v.Enabled = true
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for key, val := range fields {
		if string(val) == "null" && key != "operation" && key != "source_instance" && key != "target_instance" {
			return fmt.Errorf("invalid %s", key)
		}
	}
	for _, s := range []*string{&v.ID, &v.SourceType, &v.TargetType, &v.Service, &v.Method, &v.Path, v.SourceInstance, v.TargetInstance, v.Operation} {
		if s != nil && (*s == "" || utf8.RuneCountInString(*s) > 256) {
			return fmt.Errorf("invalid policy field")
		}
	}
	if v.Effect != "allow" && v.Effect != "deny" {
		return fmt.Errorf("invalid effect")
	}
	if strings.ToUpper(v.Method) != v.Method {
		return fmt.Errorf("method must be uppercase")
	}
	if !strings.HasPrefix(v.Path, "/") || (strings.Contains(v.Path, "*") && (!strings.HasSuffix(v.Path, "/*") || strings.Count(v.Path, "*") != 1)) {
		return fmt.Errorf("invalid path")
	}
	*r = Rule(v)
	return nil
}

func pathMatches(pattern, path string) bool {
	if strings.Contains(pattern, "{ref}") {
		re := strings.ReplaceAll(regexp.QuoteMeta(pattern), `\{ref\}`, "[0-9]+")
		return regexp.MustCompile("^" + re + "$").MatchString(path)
	}
	if base, ok := strings.CutSuffix(pattern, "/*"); ok {
		return path == base || strings.HasPrefix(path, base+"/")
	}
	return pattern == path
}
func optional(want *string, got string) bool { return want == nil || *want == got }
func (p Rule) matches(r Request) bool {
	return p.Enabled && p.SourceType == r.SourceType && p.TargetType == r.TargetType && p.Service == r.Service && p.Method == r.Method &&
		optional(p.SourceInstance, r.SourceInstance) && optional(p.TargetInstance, r.TargetInstance) && optional(p.Operation, r.Operation) && pathMatches(p.Path, r.Path)
}
func (p Rule) outranks(other Rule) bool {
	if p.Effect != other.Effect {
		return p.Effect == "deny"
	}
	if p.Priority != other.Priority {
		return p.Priority > other.Priority
	}
	return p.ID > other.ID
}
func Evaluate(r Request, rules []Rule, revoked bool, version int) Decision {
	d := Decision{PolicyVersion: version, Reason: "no_matching_policy"}
	if revoked {
		d.Reason = "revoked"
		return d
	}
	var best *Rule
	for i := range rules {
		p := &rules[i]
		if p.matches(r) && (best == nil || p.outranks(*best)) {
			best = p
		}
	}
	if best != nil {
		d.Reason = "policy_match"
		d.Allow = best.Effect == "allow"
		d.PolicyID = &best.ID
	}
	return d
}
