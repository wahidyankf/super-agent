package jirastub

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// issueIDBase and projectIDBase start the numeric IDs of the numbered issues and projects.
const (
	issueIDBase   = 20000
	projectIDBase = 30000
)

// Config is everything a stub holds: the synthetic credentials, the dataset, the faults, and the cookie. The end-to-end
// layer writes a Config as JSON and gives it to the jirastubcmd process, so the process answers exactly what the test
// configured. A nil Fault means no fault is set. FaultLeft counts the replies the fault still applies to, where zero with
// a fault set means every reply, as SetFault does.
type Config struct {
	Email     string               `json:"Email"`
	Token     string               `json:"Token"`
	Account   Account              `json:"Account"`
	Projects  []Project            `json:"Projects"`
	Issues    []Issue              `json:"Issues"`
	Comments  map[string][]Comment `json:"Comments"`
	Fault     *Fault               `json:"Fault"`
	FaultLeft int                  `json:"FaultLeft"`
	Cookie    string               `json:"Cookie"`
	// RawDescriptions holds, by issue key, each description that is not valid JSON. The issue itself carries a nil
	// description in Issues, because a JSON encoder cannot write such a description, and ApplyConfig puts it back.
	RawDescriptions map[string]string `json:"RawDescriptions"`
}

// splitRawDescriptions returns a copy of issues with each description that is not valid JSON removed, and the removed text
// by issue key. A nil description is the JSON null, so it stays in the copy.
func splitRawDescriptions(issues []Issue) ([]Issue, map[string]string) {
	out := append([]Issue(nil), issues...)
	var raw map[string]string
	for index := range out {
		rawMessage := out[index].Description
		if len(rawMessage) == 0 || json.Valid(rawMessage) {
			continue
		}
		if raw == nil {
			raw = map[string]string{}
		}
		raw[out[index].Key] = string(rawMessage)
		out[index].Description = nil
	}
	return out, raw
}

// Config returns a snapshot of everything the stub holds, as a value that ApplyConfig can load into another stub.
func (s *Stub) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	issues, raw := splitRawDescriptions(s.issues)
	config := Config{
		Email:           s.email,
		Token:           s.token,
		Account:         s.account,
		Projects:        append([]Project(nil), s.projects...),
		Issues:          issues,
		Comments:        copyComments(s.comments),
		FaultLeft:       s.faultLeft,
		Cookie:          s.cookie,
		RawDescriptions: raw,
	}
	if s.hasFault {
		f := s.fault
		config.Fault = &f
	}
	return config
}

// ApplyConfig replaces everything the stub holds with c. A fault in c with FaultLeft of zero applies to every reply.
func (s *Stub) ApplyConfig(config Config) {
	s.SetCredentials(config.Email, config.Token)
	s.SetAccount(config.Account)
	s.SetProjects(config.Projects)
	issues := append([]Issue(nil), config.Issues...)
	for i := range issues {
		if raw, ok := config.RawDescriptions[issues[i].Key]; ok {
			issues[i].Description = json.RawMessage(raw)
		}
	}
	s.SetIssues(issues)
	s.SetComments(config.Comments)
	s.mu.Lock()
	s.cookie = config.Cookie // the Set-Cookie value, as Config reports it
	s.mu.Unlock()
	if config.Fault == nil {
		s.ClearFault()
		return
	}
	if config.FaultLeft == 0 {
		s.SetFault(*config.Fault)
		return
	}
	s.SetFaultFirst(config.FaultLeft, *config.Fault)
}

// NewIssue returns one open task of the project in key, with the description as given. A nil description is the JSON null.
// Its ID follows the key's number, so two issues of one test never share an ID.
func NewIssue(key, summary string, description json.RawMessage) Issue {
	_, number, _ := strings.Cut(key, "-")
	if len(description) == 0 {
		description = json.RawMessage(`null`)
	}
	return Issue{
		ID: strconv.Itoa(issueIDBase + atoi(number)), Key: key, Summary: summary, Type: "Task", Status: "To Do",
		Priority: "Medium", Reporter: "Fixture Author", Created: "2026-11-05T11:00:00.000+0700",
		Updated: "2026-11-05T12:00:00.000+0700", Labels: []string{}, Description: description,
		Resolution: "",
		Assignee:   "",
		Parent:     "",
		Due:        "",
	}
}

// NumberedIssues returns n issues of the project, numbered 1 to n, with a plain summary and no description.
func NumberedIssues(project string, n int) []Issue {
	out := make([]Issue, 0, n)
	for i := 1; i <= n; i++ {
		key := fmt.Sprintf("%s-%d", project, i)
		out = append(out, NewIssue(key, fmt.Sprintf("Numbered issue %d", i), nil))
	}
	return out
}

// NumberedProjects returns n projects with keys PRJ1 to PRJn. Each one has a plain name and the classic style.
func NumberedProjects(n int) []Project {
	out := make([]Project, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, Project{
			ID: strconv.Itoa(projectIDBase + i), Key: fmt.Sprintf("PRJ%d", i), Name: fmt.Sprintf("Numbered project %d", i),
			Type: "software", Style: "classic",
		})
	}
	return out
}
