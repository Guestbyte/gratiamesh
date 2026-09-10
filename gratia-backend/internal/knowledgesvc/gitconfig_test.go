package knowledgesvc

import "testing"

func TestGitRepoConfig_HTTPSCloneURL(t *testing.T) {
	cfg := GitRepoConfig{
		RepoURL:  "code.example.com/group/repo",
		UserName: "user",
		UserPAT:  "pat",
	}
	if _, err := ValidateGitRepoConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got := cfg.HTTPSCloneURL()
	want := "https://code.example.com/group/repo.git"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
