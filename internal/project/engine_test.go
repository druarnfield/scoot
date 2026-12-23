package project_test

import (
	"strings"
	"testing"
)

func TestAnEngineValueThatDiffersFromTheRunningVersionIsAProblem(t *testing.T) {
	p := load(t, validProject()).Project // engine: 0.3.0, on line 2

	if problem, differs := p.EngineProblem("0.3.0"); differs {
		t.Errorf("the same version is reported: %+v", problem)
	}
	for _, running := range []string{"0.3.1", "0.4.0", "1.0.0", "0.3.0-rc1"} {
		problem, differs := p.EngineProblem(running)
		if !differs {
			t.Errorf("running %s: no problem", running)
			continue
		}
		if problem.Path != "scoot_project.yaml" || problem.Line != 2 || problem.Column != 9 {
			t.Errorf("running %s: problem at %s:%d:%d, want scoot_project.yaml:2:9", running, problem.Path, problem.Line, problem.Column)
		}
		if !strings.Contains(problem.Message, "0.3.0") || !strings.Contains(problem.Message, running) {
			t.Errorf("running %s: %q does not name both versions", running, problem.Message)
		}
		if want := "https://github.com/druarnfield/scoot/releases/tag/v0.3.0"; !strings.Contains(problem.Message, want) {
			t.Errorf("running %s: %q does not say the project's release is at %s", running, problem.Message, want)
		}
	}
}

func TestADevBuildSkipsTheEngineComparison(t *testing.T) {
	p := load(t, validProject()).Project
	if problem, differs := p.EngineProblem("dev"); differs {
		t.Errorf("a dev build reports %+v", problem)
	}
}

func TestAnEngineValueThatCouldNotBeReadIsReportedOnce(t *testing.T) {
	f := validProject().replace(t, "scoot_project.yaml", "engine: 0.3.0", "engine: [0, 3]")
	loaded := load(t, f)
	wantProblems(t, loaded, "scoot_project.yaml:2: engine: expected a string, found a list")
	if problem, differs := loaded.Project.EngineProblem("0.4.0"); differs {
		t.Errorf("reported again: %+v", problem)
	}
}
