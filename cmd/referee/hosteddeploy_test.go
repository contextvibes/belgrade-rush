package main

import (
	"strings"
	"testing"
)

// The hosted-taxi service and the guide's values in infra/deploy-referee.sh
//, run in --dry-run against the stubs of customurl_test.go.

func TestDeployHostedService(t *testing.T) {
	const image = "europe-west4-docker.pkg.dev/my-rush-project/belgrade-rush/car:v1"
	env := append([]string{"HOSTED=1", "IMAGE=" + image, "GUIDE_START=10:00"}, projectEnv...)
	out, err, calls := runScript(t, "deploy-referee.sh", env, "--dry-run")
	if err != nil {
		t.Fatalf("dry run failed: %v\n%s", err, out)
	}
	const hosted = "+ gcloud run deploy hosted --project=my-rush-project --region=europe-west4 "
	const grant = "+ gcloud run services add-iam-policy-binding hosted --project=my-rush-project --region=europe-west4 " +
		"--member=serviceAccount:referee@my-rush-project.iam.gserviceaccount.com --role=roles/run.invoker --quiet"
	const referee = "+ gcloud run deploy referee --project=my-rush-project "
	last := -1
	for _, want := range []string{hosted, grant, referee} { // in this order: the referee needs the URL
		i := strings.Index(out, want)
		if i <= last {
			t.Errorf("dry run does not print, in order, %q\n%s", want, out)
		}
		last = i
	}
	line := func(prefix string) string {
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, prefix) {
				return l
			}
		}
		return ""
	}
	for _, want := range []string{"--command=/hosted", "--no-allow-unauthenticated", "--service-account=hosted@my-rush-project.iam.gserviceaccount.com"} {
		if l := line(hosted); !strings.Contains(l, want) {
			t.Errorf("the hosted deploy lacks %q: %s", want, l)
		}
	}
	// "allUsers" or an unauthenticated flag on the hosted service would open it to anyone.
	if l := line(hosted); strings.Contains(strings.ReplaceAll(l, "--no-allow-unauthenticated", ""), "allow-unauthenticated") {
		t.Errorf("the hosted service is public: %s", l)
	}
	if strings.Count(out, "roles/run.invoker") != 1 || strings.Contains(out, "allUsers") {
		t.Errorf("more than the referee's one invoker grant:\n%s", out)
	}
	for _, want := range []string{
		",RUSH_IMAGE=" + image,
		",RUSH_GUIDE_START=10:00",
		",RUSH_REFEREE_SA=referee@my-rush-project.iam.gserviceaccount.com",
		",RUSH_HOSTED_URL=https://hosted-<project-number>.europe-west4.run.app ",
	} {
		if l := line(referee); !strings.Contains(l, want) {
			t.Errorf("the referee's env lacks %q: %s", want, l)
		}
	}
	if !strings.Contains(out, " HOSTED=1 infra/bootstrap.sh") {
		t.Errorf("bootstrap.sh is not told of the hosted service account:\n%s", out)
	}
	if strings.TrimSpace(calls) != "gcloud config get-value account" {
		t.Errorf("dry run called more than the account read:\n%s", calls)
	}
}

// Without the hosted values a deploy has no second service and none of their env.
func TestDeployWithoutTheNewValuesIsAsBefore(t *testing.T) {
	out, err, _ := runScript(t, "deploy-referee.sh", projectEnv, "--dry-run")
	if err != nil {
		t.Fatalf("dry run failed: %v\n%s", err, out)
	}
	for _, not := range []string{"hosted", "HOSTED", "RUSH_IMAGE", "RUSH_GUIDE_START", "RUSH_CREDIT_LASTS", "run.invoker"} {
		if strings.Contains(out, not) {
			t.Errorf("a deploy without the new values prints %q:\n%s", not, out)
		}
	}
}

// The README's recipe gives none of HOSTED, IMAGE and GUIDE_START, and steps 3 and 5 of the guide
// still show the account to grant: the referee's service account goes out on every deploy.
func TestDeployAlwaysGivesTheRefereeAccount(t *testing.T) {
	const sa = ",RUSH_REFEREE_SA=referee@my-rush-project.iam.gserviceaccount.com,"
	for _, extra := range [][]string{nil, {"HOSTED=1"}, {"GUIDE_START=10:00"}} {
		out, err, _ := runScript(t, "deploy-referee.sh", append(append([]string{}, extra...), projectEnv...), "--dry-run")
		if err != nil {
			t.Fatalf("%v: dry run failed: %v\n%s", extra, err, out)
		}
		var referee string
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "+ gcloud run deploy referee ") {
				referee = l
			}
		}
		if !strings.Contains(referee, sa) {
			t.Errorf("%v: the referee's env lacks %q: %s", extra, sa, referee)
		}
	}
}

// A comma would split --set-env-vars; each is refused before any call.
func TestDeployRefusesBadGuideValues(t *testing.T) {
	for _, kv := range []string{"IMAGE=a/b:c,d", "IMAGE=a b", "GUIDE_START=10:00,x", "GUIDE_START=ten", "GUIDE_START=25:00", "HOSTED=yes",
		"CREDIT_LASTS=8h", "CREDIT_LASTS=8 hours,x", "CREDIT_LASTS=eight hours"} {
		out, err, calls := runScript(t, "deploy-referee.sh", append([]string{kv}, projectEnv...), "--dry-run")
		name := strings.SplitN(kv, "=", 2)[0]
		if err == nil || !strings.Contains(out, name+" is ") {
			t.Errorf("%s was not refused:\n%s", kv, out)
		}
		if calls != "" {
			t.Errorf("%s: called before the refusal:\n%s", kv, calls)
		}
	}
}

// How long the credit lasts reaches the service as RUSH_CREDIT_LASTS, and START, the old name of
// GUIDE_START, is refused rather than dropped without a word.
func TestDeployCreditLastsAndGuideStart(t *testing.T) {
	out, err, _ := runScript(t, "deploy-referee.sh", append([]string{"CREDIT_LASTS=8 hours"}, projectEnv...), "--dry-run")
	if err != nil || !strings.Contains(out, ",RUSH_CREDIT_LASTS=8 hours,") || !strings.Contains(out, "lasts:   8 hours") {
		t.Errorf("CREDIT_LASTS does not reach the service: %v\n%s", err, out)
	}
	out, err, calls := runScript(t, "deploy-referee.sh", append([]string{"START=10:00"}, projectEnv...), "--dry-run")
	if err == nil || !strings.Contains(out, "START is now GUIDE_START") || calls != "" {
		t.Errorf("START was not refused before any call: %v\n%s\n%s", err, out, calls)
	}
}

func TestBootstrapMakesTheHostedAccountOnlyWhenAsked(t *testing.T) {
	const create = "+ gcloud iam service-accounts create hosted --project=my-rush-project"
	out, err, _ := runScript(t, "bootstrap.sh", []string{"PROJECT=my-rush-project", "HOSTED=1"}, "--dry-run")
	if err != nil || !strings.Contains(out, create) {
		t.Errorf("HOSTED=1 does not print %q: %v\n%s", create, err, out)
	}
	out, err, _ = runScript(t, "bootstrap.sh", []string{"PROJECT=my-rush-project"}, "--dry-run")
	if err != nil || strings.Contains(out, "create hosted") {
		t.Errorf("without HOSTED the account is made, or the run failed: %v\n%s", err, out)
	}
}
