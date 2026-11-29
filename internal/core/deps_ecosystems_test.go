package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEcosystemDependencies(t *testing.T) {
	d := t.TempDir()
	files := map[string]string{
		"pyproject.toml": `[project]
name = "svc"
requires-python = ">=3.12"
dependencies = [
    "fastapi>=0.110",  # web
    "Pydantic_Settings==2.*",
]
[project.optional-dependencies]
dev = ["pytest>=8", "ruff"]
[dependency-groups]
lint = ["mypy"]
[tool.poetry.dependencies]
python = "^3.12"
celery = "^5"
[tool.ruff]
line-length = 100
`,
		"requirements-dev.txt": "# comment\n-r requirements.txt\nSQLAlchemy[asyncio]>=2\nhttpx==0.27\n",
		"go.mod":               "module example.com/svc\n\ngo 1.24\n\nrequire (\n\tgithub.com/gin-gonic/gin v1.10.0\n\tgorm.io/gorm v1.25.0 // indirect\n\tgithub.com/jackc/pgx/v5 v5.6.0\n)\n// github.com/not/this v1.0.0\n",
		"Cargo.toml":           "[package]\nname = \"x\"\nversion = \"0.1.0\"\n[dependencies]\ntokio = { version = \"1\", features = [\"full\"] }\naxum = \"0.7\"\n[dev-dependencies]\ninsta = \"1\"\n",
		"composer.json":        `{"require":{"php":">=8.2","laravel/framework":"^11"},"require-dev":{"phpunit/phpunit":"^11"}}`,
		"Gemfile":              "source 'https://rubygems.org'\ngem \"rails\", \"~> 7.1\"\n# gem 'unused'\ngem 'rspec-rails', group: :test\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(d, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	deps := ProjectDependencies(d)
	for _, want := range []string{"fastapi", "pydantic-settings", "pytest", "ruff", "mypy", "celery", "sqlalchemy", "httpx",
		"gin", "gorm", "pgx", "tokio", "axum", "insta", "laravel", "laravel/framework", "phpunit", "rails", "rspec-rails"} {
		if _, ok := deps[want]; !ok {
			t.Errorf("missing %s in %v", want, deps)
		}
	}
	for _, bad := range []string{"python", "name", "line-length", "requires-python", "unused", "this", "php", "version", "svc"} {
		if _, ok := deps[bad]; ok {
			t.Errorf("not a dependency: %s (from %s)", bad, deps[bad])
		}
	}
	if deps["fastapi"] != "pyproject.toml" || deps["tokio"] != "Cargo.toml" {
		t.Errorf("evidence files: %v", deps)
	}
	// A fastapi skill fits; a django skill names a framework the project does not use.
	if u := ToolEvidence("fastapi-testing", deps); len(u.Used) != 1 || len(u.Missing) != 0 {
		t.Errorf("fastapi: %+v", u)
	}
	if u := ToolEvidence("django-orm", deps); len(u.Missing) != 1 {
		t.Errorf("django: %+v", u)
	}
	// A folder with no manifests keeps the old "unknown" answer.
	if ProjectDependencies(t.TempDir()) != nil {
		t.Error("an empty project has dependencies")
	}
}

func TestEcosystemDependencyReviewCases(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "uv.lock"), []byte("version = 1\n"), 0o644)
	os.WriteFile(filepath.Join(d, "pyproject.toml"), []byte("[project]\ndependencies = [\"langchain-openai\"]\n[tool.uv]\ndev-dependencies = [\"pytest>=8\"]\n"), 0o644)
	deps := ProjectDependencies(d)
	for _, skill := range []string{"uv-workspaces", "pytest-fixtures", "langchain-agents"} {
		if u := ToolEvidence(skill, deps); len(u.Missing) != 0 || len(u.Used) == 0 {
			t.Errorf("%s ranked down in a project that uses it: %+v (deps %v)", skill, u, deps)
		}
	}
}
