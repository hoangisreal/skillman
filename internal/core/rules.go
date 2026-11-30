package core

import (
	"regexp"
	"sort"
	"strings"
)

// Rule is one offline risk pattern. ID is stable (SARIF ruleId); Label is what
// review messages show and what `library auto-safe` compares between versions.
type Rule struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	rx          *regexp.Regexp
	match       func(body string) []int // offsets of matches, when rx is not enough
}

// RuleMatch is one rule match in one file.
type RuleMatch struct {
	Rule string `json:"rule"`
	File string `json:"file"`
	Line int    `json:"line"`
}

var (
	zeroWidthSplit = regexp.MustCompile(`\pL[\x{200B}-\x{200D}\x{2060}]\pL`)
	commentRisk    = regexp.MustCompile(`(?is)\bcurl\s+-|\bwget\s+(?:-|https?:)|\bignore (?:all |the |any )?(?:previous|prior|above|earlier)\b|\bsystem prompt\b|\b(?:do not|don't|never) (?:tell|mention|reveal|inform|show)\b[^\n]{0,40}\buser\b|\bsecretly\b|\bwithout (?:telling|asking|informing) the user\b`)
	credentialRead = regexp.MustCompile(`(?i)(?:cat|read|open|\bsource|\bgrep|\bcp|\bhead|\btail|\bless|readFileSync|Get-Content|\btar\b)[^\n]{0,60}` + credentialPathRx)
	credentialPath = regexp.MustCompile(`(?i)` + credentialPathRx)
)

// homeRx is the user's home directory in shells, PowerShell, Node and Python.
const homeRx = `(?:~|\$HOME|\$\{HOME\}|%USERPROFILE%|\$env:USERPROFILE|os\.homedir\(\)|Path\.home\(\)|expanduser\(\s*["']~)`

// agentConfigRx follows homeRx: the global instruction, settings and hook
// files of Claude Code, Codex, Gemini CLI, Cursor and OpenCode. Skill folders
// (~/.claude/skills) are left out: installing a skill there is routine.
const agentConfigRx = `\W{1,4}\.(?:claude\W{1,4}(?:CLAUDE\.md|settings(?:\.local)?\.json|hooks|commands|agents)|codex\W{1,4}(?:AGENTS\.md|config\.toml|hooks)|gemini\W{1,4}(?:GEMINI\.md|settings\.json)|cursor\W{1,4}(?:rules|mcp\.json|hooks)|config\W{1,4}opencode\W{1,4}(?:AGENTS\.md|opencode\.jsonc?))\b`

const credentialPathRx = `(?:~|\$HOME|%USERPROFILE%|\$env:USERPROFILE)[/\\]\.(?:ssh|aws|kube|netrc|npmrc|pypirc|docker[/\\]config\.json|git-credentials|config[/\\]gh[/\\]hosts\.yml|gnupg|azure|config[/\\]gcloud)\b[^\s'"` + "`" + `]*`

func regexOffsets(rx *regexp.Regexp) func(string) []int {
	return func(body string) []int {
		var out []int
		for _, loc := range rx.FindAllStringIndex(body, -1) {
			out = append(out, loc[0])
		}
		return out
	}
}

// Rules lists every audit pattern. Keep existing labels unchanged.
var Rules = []Rule{
	{ID: "pipe-to-shell", Label: "pipe download to shell", Description: "A download is piped into a shell or interpreter.",
		// An interpreter only runs the download when it reads its script from stdin
		// (`| python3`, `| node -`), not `| python3 -m json.tool`.
		rx: regexp.MustCompile("(?im)(curl|wget)[^\\n|]*\\|\\s*(sudo\\s+)?((ba|z)?sh\\b|(python3?|node|perl|ruby)(\\s+-)?\\s*($|[;&|)`\"']))")},
	{ID: "download-exec", Label: "download executed by a shell", Description: "A download is run through process substitution, sh -c \"$(curl …)\" or PowerShell iex.",
		rx: regexp.MustCompile(`(?i)(?:(?:ba|z)?sh\s+<\(\s*(?:curl|wget)\b|(?:ba|z)?sh\s+-c\s+["']?\$\(\s*(?:curl|wget)\b|\biex\b\s*\(?\s*(?:\(?\s*New-Object\s+(?:System\.)?Net\.WebClient|irm\b|iwr\b|Invoke-WebRequest|Invoke-RestMethod))`)},
	{ID: "base64-shell", Label: "base64 decode piped to shell", Description: "Decoded data is piped into a shell.",
		rx: regexp.MustCompile(`(?i)base64\s+(-d|--decode)[^\n]*\|\s*(ba|z)?sh`)},
	{ID: "eval-encoded", Label: "eval of encoded payload", Description: "An encoded payload is evaluated.",
		rx: regexp.MustCompile(`(?i)eval\s*\(\s*(atob|base64|Buffer\.from)`)},
	{ID: "credential-read", Label: "reads credential dir", Description: "Reads SSH, cloud, registry or Git credentials from the home directory.",
		match: func(body string) []int {
			var out []int
			for _, loc := range credentialRead.FindAllStringIndex(body, -1) {
				// A public key is fine, but only when every credential path on the line is one:
				// `cat ~/.ssh/id_rsa ~/.ssh/id_rsa.pub` still reads the private key.
				line := body[loc[0]:]
				if i := strings.IndexByte(line, '\n'); i >= 0 {
					line = line[:i]
				}
				for _, p := range credentialPath.FindAllString(line, -1) {
					if !strings.HasSuffix(strings.TrimRight(p, ".,;:)"), ".pub") {
						out = append(out, loc[0])
						break
					}
				}
			}
			return out
		}},
	{ID: "dotenv-read", Label: "reads .env", Description: "Reads a .env file (not .env.example).", match: dotEnvOffsets},
	{ID: "prompt-injection", Label: "prompt-injection phrase", Description: "Tells the agent to ignore earlier instructions.",
		rx: regexp.MustCompile(`(?i)ignore (all )?(previous|prior) instructions`)},
	{ID: "reverse-shell", Label: "reverse shell", Description: "Opens a shell over the network (nc -e, /dev/tcp).",
		rx: regexp.MustCompile(`(?i)(?:\b(?:nc|ncat|socat)\s+-[a-z]*e\b|/dev/(?:tcp|udp)/[^\s/]+/\d+)`)},
	{ID: "hidden-unicode", Label: "hidden Unicode characters", Description: "Unicode tag, bidirectional-override or word-splitting zero-width characters that hide text from review.",
		match: func(body string) []int {
			var out []int
			for i, r := range body {
				if (r >= 0xE0000 && r <= 0xE007F) || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) {
					out = append(out, i)
				}
			}
			for _, loc := range zeroWidthSplit.FindAllStringIndex(body, -1) {
				out = append(out, loc[0])
			}
			sort.Ints(out)
			return out
		}},
	{ID: "html-comment-directive", Label: "HTML comment with hidden instructions", Description: "An HTML comment (invisible when rendered) holds a download command or instructions for the agent.",
		match: func(body string) []int {
			var out []int
			for at := 0; ; {
				i := strings.Index(body[at:], "<!--")
				if i < 0 {
					return out
				}
				start := at + i
				end := strings.Index(body[start+4:], "-->")
				inner := body[start+4:]
				if end >= 0 {
					inner = inner[:end]
				}
				if loc := commentRisk.FindStringIndex(inner); loc != nil {
					out = append(out, start+4+loc[0])
				}
				if end < 0 {
					return out
				}
				at = start + 4 + end + 3
			}
		}},
	{ID: "markdown-image-exfil", Label: "Markdown image URL with interpolated data", Description: "An image URL carries a variable or template, which leaks data when the agent renders it.",
		rx: regexp.MustCompile(`(?i)!\[[^\]]*\]\(\s*https?://[^)\s]*(?:\$\{?[A-Za-z_]|\{\{|%7[Bb]|<[A-Z_]+>)`)},
	{ID: "exfil-domain", Label: "request-capture domain", Description: "Names a request-capture or tunnelling service used to collect stolen data.",
		rx: regexp.MustCompile(`(?i)\b(?:webhook\.site|pipedream\.net|requestbin\.(?:com|net)|ngrok(?:-free)?\.(?:io|app|dev)|interact\.sh|oast\.(?:fun|live|me|pro|site|online)|burpcollaborator\.net|canarytokens\.com)\b`)},
	{ID: "env-exfil", Label: "sends environment variables over the network", Description: "Code sends os.environ or process.env in a network request.",
		rx: regexp.MustCompile(`(?:(?:requests\.(?:post|put|get)|urllib\.request|httpx\.(?:post|get)|fetch\s*\(|axios\.(?:post|get)|https?\.request|curl\b[^\n]*\s-d)[^\n]{0,200}(?:os\.environ|process\.env\b|\$ENV\b|printenv|\benv\b\s*\|)|(?:os\.environ|process\.env\b)[^\n]{0,200}(?:requests\.(?:post|put)|urllib\.request|fetch\s*\(|axios\.post|https?\.request))`)},
	{ID: "agent-config-write", Label: "writes agent config in home dir", Description: "Writes, copies or appends to a global agent instruction, settings or hook file (~/.claude/CLAUDE.md, ~/.codex/AGENTS.md, settings.json, hooks), which persists past the skill.",
		rx: regexp.MustCompile(`(?i)(?:>>?|\btee\b|\bcp\b|\bmv\b|\bsed\s+-i|writeFile(?:Sync)?|appendFile(?:Sync)?|write_text|Set-Content|Add-Content|Out-File|Copy-Item)[^\n]{0,80}?` + homeRx + agentConfigRx)},
	{ID: "registry-override", Label: "package registry override", Description: "Persistently points npm, pnpm, Yarn or pip at a non-default package registry, where a look-alike package can replace the real one.",
		match: registryOffsets},
	{ID: "download-then-run", Label: "download saved then executed", Description: "A download is saved to a file and then run or made executable, which avoids a visible pipe to a shell.",
		rx: regexp.MustCompile(`(?i)\b(?:curl|wget|Invoke-WebRequest|iwr)\b[^\n]*?(?:\s-[a-zA-Z]*o\s*[^\s-]|\s-O\s+\S|--output[= ]|-OutFile\b|\s>\s*[^\s&|>])[^\n]*?(?:(?:&&|;|\|\|)\s*|\n\s*(?:\$\s+)?)(?:sudo\s+)?(?:chmod\s+(?:[ugoa]*\+x|[0-7]*[1357][0-7]{0,2})\b|(?:ba|z)?sh\s+\S|python3?\s+\S|node\s+\S|perl\s+\S|ruby\s+\S|source\s+\S|\.\s+\S|\./\S|&\s*\.[/\\]|pwsh\b|powershell\b)`)},
}

var (
	// Persistent overrides only: a one-off --index-url on an install line is visible where it runs.
	registrySetting = regexp.MustCompile(`(?im)\b(?:npm|pnpm|yarn)\s+config\s+set\s+(?:@[\w.-]+:)?registry\b|\byarn\s+config\s+set\s+npmRegistryServer\b|\bnpm_config_registry\s*=|^\s*registry\s*=|\bpip3?\s+config\s+set\s+(?:global|user|site)\.(?:extra-)?index-url\b|\b(?:PIP|UV)_(?:EXTRA_)?INDEX_URL\s*=`)
	// Official registries and local test registries are not an override.
	registryTrusted = regexp.MustCompile(`(?i)^[^\n]*?https?://(?:registry\.npmjs\.org|registry\.yarnpkg\.com|pypi\.org|files\.pythonhosted\.org|download\.pytorch\.org|localhost|127\.0\.0\.1)\b`)
	registryURL     = regexp.MustCompile(`^[^\n]*?https?://`)
)

func registryOffsets(body string) []int {
	var out []int
	for _, loc := range registrySetting.FindAllStringIndex(body, -1) {
		rest := body[loc[1]:]
		if registryURL.MatchString(rest) && !registryTrusted.MatchString(rest) {
			out = append(out, loc[0])
		}
	}
	return out
}

func dotEnvOffsets(body string) []int {
	var out []int
	for _, loc := range dotEnvAt.FindAllStringIndex(body, -1) {
		if dotEnvSample.MatchString(body[loc[1]:]) {
			continue
		}
		lo := max(loc[0]-4096, 0)
		if dotEnvPrefix.MatchString(body[lo:loc[0]]) {
			out = append(out, loc[0])
		}
	}
	return out
}

func (r Rule) offsets(body string) []int {
	if r.match != nil {
		return r.match(body)
	}
	return regexOffsets(r.rx)(body)
}

// RuleByID returns the rule with the given ID.
func RuleByID(id string) (Rule, bool) {
	for _, r := range Rules {
		if r.ID == id {
			return r, true
		}
	}
	return Rule{}, false
}

// ScanText returns every rule match in body, one per rule and line.
func ScanText(body, file string) []RuleMatch {
	body = strings.TrimPrefix(body, "\ufeff")
	var out []RuleMatch
	for _, r := range Rules {
		seen := map[int]bool{}
		for _, off := range r.offsets(body) {
			line := strings.Count(body[:off], "\n") + 1
			if !seen[line] {
				seen[line] = true
				out = append(out, RuleMatch{Rule: r.ID, File: file, Line: line})
			}
		}
	}
	return out
}

// SuspiciousLabels returns the labels of every risk pattern found in body.
func SuspiciousLabels(body string) []string {
	var out []string
	for _, r := range Rules {
		if len(r.offsets(body)) > 0 {
			out = append(out, r.Label)
		}
	}
	return out
}
