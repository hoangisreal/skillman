package core

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Static quality checks. An agent sees only a skill's name and description
// until it decides to load the skill, so most points go to whether the
// description says when to use it. Benchmarks found most skills change
// nothing in agent results; a vague trigger is the cheapest cause to rule out.

// QualityIssue is one deduction from a skill's score.
type QualityIssue struct {
	Check   string `json:"check"`
	Points  int    `json:"points"`
	Message string `json:"message"`
}

// QualityReport is the static quality score of one skill, 0 to 100.
type QualityReport struct {
	Name   string         `json:"name"`
	Path   string         `json:"path"`
	Score  int            `json:"score"`
	Tokens int            `json:"tokens"`
	Issues []QualityIssue `json:"issues"`
}

// TriggerOverlap is a pair of skills whose descriptions would load on the same
// requests, so the agent picks between them by chance.
type TriggerOverlap struct {
	A      string   `json:"a"`
	B      string   `json:"b"`
	Score  int      `json:"score"` // percent of shared description words (Jaccard)
	Shared []string `json:"shared"`
}

// LintReport is the result of Lint.
type LintReport struct {
	Skills   []QualityReport  `json:"skills"`
	Overlaps []TriggerOverlap `json:"overlaps"`
}

var (
	triggerPhrase = regexp.MustCompile(`(?i)\b(?:use (?:it |this |this skill |only |it only )?(?:when|for|to|if|whenever|before|after|on|in)\b|when (?:the user|you|a user|asked|working|writing|building|adding|reviewing|debugging|creating)\b|triggers? (?:on|when|for)\b|invoke (?:when|for)\b|(?:for|on) (?:tasks|requests|questions) (?:that|about|involving)\b|applies (?:when|to)\b)`)
	firstPerson   = regexp.MustCompile(`(?i)^\s*(?:i|we)\b|\b(?:i can|i will|i'll|we will|let me)\b`)
	mdLink        = regexp.MustCompile(`\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)
)

// OverlapThreshold is the share of description words (Jaccard, percent) at
// which two skills compete for the same requests.
const OverlapThreshold = 45

// SkillQuality scores one skill folder.
func SkillQuality(d, name string) QualityReport {
	r := QualityReport{Name: name, Path: d, Issues: []QualityIssue{}}
	add := func(check string, points int, msg string) {
		r.Issues = append(r.Issues, QualityIssue{check, points, msg})
	}
	errs, _, _ := CheckSkill(d, name)
	for _, e := range errs {
		add("invalid", 40, e)
	}
	text, err := ReadText(filepath.Join(d, "SKILL.md"))
	if err == nil {
		fm, _ := ParseFrontmatter(text)
		desc := collapseWS(getStr(fm, "description"))
		switch n := len([]rune(desc)); {
		case n == 0:
			// CheckSkill already reports a missing description.
		case n < 40:
			add("description-short", 25, fmt.Sprintf("description has %d characters; too short to tell the agent when to load the skill", n))
		case n < 80:
			add("description-short", 10, fmt.Sprintf("description has %d characters; name the tasks and the words a user would say", n))
		case n > 1024:
			add("description-long", 20, fmt.Sprintf("description has %d characters, over the 1024 that agents read", n))
		}
		if desc != "" && !triggerPhrase.MatchString(desc) {
			add("no-trigger", 15, `description says what the skill does but not when to use it (add "Use when …")`)
		}
		if firstPerson.MatchString(desc) {
			add("first-person", 5, "write the description in the third person; it is read as part of the system prompt")
		}
		body := frontmatterBody(text)
		lines := strings.Split(strings.TrimSpace(body), "\n")
		nonEmpty := 0
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				nonEmpty++
			}
		}
		switch {
		case nonEmpty < 3:
			add("body-empty", 15, "SKILL.md has almost no instructions after the frontmatter")
		case len(lines) > 500:
			add("body-long", 10, fmt.Sprintf("SKILL.md body has %d lines; keep it under 500 and move detail into references/", len(lines)))
		}
		broken := 0
		for _, m := range mdLink.FindAllStringSubmatch(body, -1) {
			target := m[1]
			if i := strings.IndexAny(target, "#?"); i >= 0 {
				target = target[:i]
			}
			if target == "" || strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "/") {
				continue
			}
			if u, err := url.PathUnescape(target); err == nil {
				target = u
			}
			// A lexical check: insideDir resolves d's symlinks, and p is not
			// resolved (macOS temp dirs live under the /var -> /private/var link).
			p := filepath.Join(d, filepath.FromSlash(target))
			rel, err := filepath.Rel(d, p)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || Exists(p) {
				continue
			}
			if broken++; broken <= 2 {
				add("broken-link", 10, "SKILL.md links to "+m[1]+", which the skill does not ship")
			}
		}
	}
	r.Score = 100
	for _, i := range r.Issues {
		r.Score -= i.Points
	}
	r.Score = max(r.Score, 0)
	r.Tokens = SkillTokens(d)
	return r
}

// frontmatterBody returns the text after the YAML frontmatter.
func frontmatterBody(text string) string {
	text = strings.TrimPrefix(text, "\ufeff")
	if !strings.HasPrefix(text, "---") {
		return text
	}
	rest := text[3:]
	if i := strings.Index(rest, "\n---"); i >= 0 {
		body := rest[i+4:]
		if j := strings.IndexByte(body, '\n'); j >= 0 {
			return body[j+1:]
		}
		return ""
	}
	return text
}

// TriggerOverlaps lists pairs of skills whose descriptions share at least
// OverlapThreshold percent of their words. Unlike library duplicates, siblings
// from one source count: in a project they compete for the same requests.
func TriggerOverlaps(skills []QualityReport) []TriggerOverlap {
	words := make([]map[string]bool, len(skills))
	for i, s := range skills {
		if v, ok := SkillMeta(s.Path)["description"]; ok {
			words[i] = descWords(pyStr(v))
		}
	}
	out := []TriggerOverlap{}
	for i := range skills {
		for j := i + 1; j < len(skills); j++ {
			score := overlap(words[i], words[j])
			if score < OverlapThreshold || skills[i].Name == skills[j].Name {
				continue
			}
			var shared []string
			for w := range words[i] {
				if words[j][w] {
					shared = append(shared, w)
				}
			}
			sort.Strings(shared)
			if len(shared) > 8 {
				shared = shared[:8]
			}
			out = append(out, TriggerOverlap{skills[i].Name, skills[j].Name, score, shared})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

// Lint scores every skill in a project, one skill folder, or the library, and
// lists trigger overlaps between them.
func Lint(target string, library bool) (LintReport, error) {
	targets, err := auditTargets(target, library)
	if err != nil {
		return LintReport{}, err
	}
	rep := LintReport{Skills: []QualityReport{}}
	for _, t := range targets {
		if IsFile(filepath.Join(t.path, "SKILL.md")) {
			rep.Skills = append(rep.Skills, SkillQuality(t.path, t.name))
		}
	}
	rep.Overlaps = TriggerOverlaps(rep.Skills)
	return rep, nil
}
