package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A project of its own and its Cloud Run custom URL. The infra scripts run here in --dry-run
// against a stub gcloud and docker on PATH: the stub answers only `gcloud config get-value
// account` and fails everything else, as gcloud does for a project that does not exist yet,
// and logs every call, so a test also sees what was called. A stub git answers the commit
// and a clean tree, so the tests do not depend on running inside a checkout.

// stubTools puts a fake gcloud, docker and git first on PATH and returns the env and the log path.
func stubTools(t *testing.T) ([]string, string) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	stub := `#!/bin/sh
echo "$(basename "$0") $*" >> "` + log + `"
[ "$1 $2 $3" = "config get-value account" ] && { echo stub@example.com; exit 0; }
exit 1
`
	for _, name := range []string{"gcloud", "docker"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	git := "#!/bin/sh\n[ \"$1\" = rev-parse ] && echo 0123456789ab\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(git), 0o755); err != nil {
		t.Fatal(err)
	}
	return append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH")), log
}

// runScript runs an infra script with the stub tools and extra env, and returns its output,
// its error, and the calls the stubs logged.
func runScript(t *testing.T, script string, env []string, args ...string) (string, error, string) {
	t.Helper()
	base, log := stubTools(t)
	cmd := exec.Command("bash", append([]string{"../../infra/" + script}, args...)...)
	cmd.Env = append(base, env...)
	out, err := cmd.CombinedOutput()
	calls, _ := os.ReadFile(log)
	return string(out), err, string(calls)
}

// projectEnv deploys to a project other than the default.
var projectEnv = []string{"PROJECT=my-rush-project", "CITY=belgrade", "GAME=Test Rush", "JOIN_CODE=test-code"}

func TestDeployClaimsTheCustomURL(t *testing.T) {
	out, err, calls := runScript(t, "deploy-referee.sh", append(projectEnv, "DOMAIN=test-rush.cloud.run"), "--dry-run")
	if err != nil {
		t.Fatalf("dry run failed: %v\n%s", err, out)
	}
	for _, want := range []string{
		"project: my-rush-project",
		"domain:  test-rush.cloud.run",
		"+ gcloud run deploy referee --project=my-rush-project ",
		"+ gcloud beta run domain-mappings describe --domain=test-rush.cloud.run --region=europe-west4 --project=my-rush-project",
		"+ gcloud beta run domain-mappings create --service=referee --domain=test-rush.cloud.run --region=europe-west4 --project=my-rush-project",
		// The whole referrer list, set on every deploy: localhost, run.app, the custom URL.
		"+ env PROJECT=my-rush-project REGION=europe-west4 REPO=belgrade-rush REFERRERS=http://localhost:8080/*,https://referee-<project-number>.europe-west4.run.app/*,https://test-rush.cloud.run/* infra/bootstrap.sh",
		"+ curl -fsS https://test-rush.cloud.run/state",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("dry run does not print %q\n%s", want, out)
		}
	}
	// A dry run claims nothing: the stubs saw the account read and nothing else.
	if strings.TrimSpace(calls) != "gcloud config get-value account" {
		t.Errorf("dry run called more than the account read:\n%s", calls)
	}
}

func TestDeployWithoutDomainClaimsNothing(t *testing.T) {
	out, err, _ := runScript(t, "deploy-referee.sh", projectEnv, "--dry-run")
	if err != nil {
		t.Fatalf("dry run failed: %v\n%s", err, out)
	}
	if strings.Contains(out, "domain-mappings") || strings.Contains(out, "cloud.run") {
		t.Errorf("a deploy without DOMAIN mentions a custom URL:\n%s", out)
	}
	if !strings.Contains(out, "REFERRERS=http://localhost:8080/*,https://referee-<project-number>.europe-west4.run.app/* infra/bootstrap.sh") {
		t.Errorf("referrers without DOMAIN are not localhost and run.app:\n%s", out)
	}
}

func TestDeployRefusesABadDomain(t *testing.T) {
	for _, d := range []string{
		"test-rush.example.com", // not a Cloud Run custom URL
		"-rushes.cloud.run",     // starts with a hyphen
		"rushes-.cloud.run",     // ends with one
		"rushy.cloud.run",       // 5 characters, under the docs' 6
		"Test-Rush.cloud.run",   // upper case
		"test_rush.cloud.run",   // underscore
	} {
		out, err, calls := runScript(t, "deploy-referee.sh", append(projectEnv, "DOMAIN="+d), "--dry-run")
		if err == nil || !strings.Contains(out, "DOMAIN is") {
			t.Errorf("DOMAIN=%s was not refused:\n%s", d, out)
		}
		if calls != "" {
			t.Errorf("DOMAIN=%s: gcloud or docker called before the refusal:\n%s", d, calls)
		}
	}
}

// bootstrap.sh --dry-run on a project that does not exist yet runs to the end and changes
// nothing (it must not stop after `services enable`).
func TestBootstrapDryRunOnANewProject(t *testing.T) {
	out, err, calls := runScript(t, "bootstrap.sh",
		[]string{"PROJECT=my-rush-project", "BILLING=000000-000000-000000", "REFERRERS=http://localhost:8080/*,https://test-rush.cloud.run/*"}, "--dry-run")
	if err != nil {
		t.Fatalf("dry run failed: %v\n%s", err, out)
	}
	for _, want := range []string{
		"+ gcloud projects create my-rush-project ",
		"+ gcloud billing projects link my-rush-project --billing-account=000000-000000-000000",
		"--display-name=belgrade-rush-browser --api-target=service=maps-backend.googleapis.com --allowed-referrers=http://localhost:8080/*,https://test-rush.cloud.run/*",
		"+ gcloud firestore databases create --database=(default) --location=europe-west4 --project=my-rush-project",
		"done.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("bootstrap dry run does not print %q\n%s", want, out)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(calls), "\n") {
		for _, verb := range []string{" create", " update", " enable", " link", " add-iam-policy-binding", " versions add"} {
			if strings.Contains(line, verb) {
				t.Errorf("bootstrap dry run made a write call: %s", line)
			}
		}
	}
}
