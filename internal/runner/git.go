package runner

import (
	"bytes"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/rroethof/ansible-ui/internal/model"
)

// reposRoot is where repositories are checked out (shared /data volume).
func reposRoot() string {
	if v := os.Getenv("DATA_DIR"); v != "" {
		return filepath.Join(v, "repos")
	}
	return "/data/repos"
}

var checkoutLocks sync.Map

func lockCheckout(id string) func() {
	v, _ := checkoutLocks.LoadOrStore(id, new(sync.Mutex))
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// Sync clones or updates a repository into <DATA_DIR>/repos/<repoId> and checks
// out the requested branch at its latest commit.
func Sync(spec model.GitSyncSpec) model.GitSyncResult {
	defer lockCheckout(spec.RepoID)()

	branch := spec.Branch
	if branch == "" {
		branch = "main"
	}

	if !validRef(branch) || !validRemote(spec.GitURL) {
		return model.GitSyncResult{Error: "invalid Git remote or branch"}
	}
	repos, dest, err := checkoutDir(spec.RepoID)
	if err != nil {
		return model.GitSyncResult{Error: err.Error()}
	}
	defer repos.Close()
	env := append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0",
		"GIT_ASKPASS=/bin/true",
	)

	// SSH key auth.
	var cleanup []string
	defer func() {
		for _, f := range cleanup {
			_ = os.Remove(f)
		}
	}()
	if spec.SSHPrivateKey != "" {
		if sshCmd, files := sshGitCommand(spec.SSHPrivateKey, spec.SSHCertificate); sshCmd != "" {
			cleanup = append(cleanup, files...)
			env = append(env, "GIT_SSH_COMMAND="+sshCmd)
		}
	}

	// HTTP(S) basic auth: inject credentials for the operation, then scrub the
	// remote URL so the password is never persisted in .git/config.
	cloneURL := spec.GitURL
	cleanURL := spec.GitURL
	if spec.Password != "" && (strings.HasPrefix(cloneURL, "http://") || strings.HasPrefix(cloneURL, "https://")) {
		if u, err := url.Parse(cloneURL); err == nil {
			user := spec.Username
			if user == "" {
				user = "git"
			}
			u.User = url.UserPassword(user, spec.Password)
			cloneURL = u.String()
		}
	}

	git := func(dir string, args ...string) (string, error) {
		cmd := gitCommand(args...)
		if dir != "" {
			cmd.Dir = dir
		}
		cmd.Env = env
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		err := cmd.Run()
		return out.String(), err
	}

	var res model.GitSyncResult
	fail := func(out string, err error) model.GitSyncResult {
		res.Error = strings.TrimSpace(scrub(out, spec.Password))
		if res.Error == "" && err != nil {
			res.Error = err.Error()
		}
		return res
	}

	if _, err := repos.Lstat(filepath.Join(spec.RepoID, ".git")); err == nil {
		// Existing checkout: force it to EXACTLY match origin/<branch>, recovering
		// from a dirty working tree (leftover/untracked files from a prior run) and
		// a force-pushed (rewritten-history) upstream.
		defer git(dest, "remote", "set-url", "origin", cleanURL)
		if out, err := git(dest, "remote", "set-url", "origin", cloneURL); err != nil {
			return fail(out, err)
		}
		// --force updates remote-tracking refs even when upstream history was rewritten.
		if out, err := git(dest, "fetch", "--prune", "--force", "origin"); err != nil {
			return fail(out, err)
		}
		// -f discards local modifications so the checkout never aborts on "untracked
		// working tree files would be overwritten".
		if out, err := git(dest, "checkout", "-f", "-B", branch, "origin/"+branch); err != nil {
			if out2, err2 := git(dest, "checkout", "-f", branch); err2 != nil {
				return fail(out+"\n"+out2, err2)
			}
		}
		if out, err := git(dest, "reset", "--hard", "origin/"+branch); err != nil {
			return fail(out, err)
		}
		// Drop any remaining untracked files/dirs so each run starts from a pristine,
		// reproducible tree (transient inventories, generated files, etc.).
		_, _ = git(dest, "clean", "-fd")
	} else {
		if err := repos.RemoveAll(spec.RepoID); err != nil {
			return fail("", err)
		}
		if out, err := git("", "clone", "--branch", branch, "--", cloneURL, dest); err != nil {
			// retry without -branch (repo default branch)
			if out2, err2 := git("", "clone", "--", cloneURL, dest); err2 != nil {
				return fail(out+"\n"+out2, err2)
			}
		}
	}
	// Scrub any persisted credentials from the remote URL.
	_, _ = git(dest, "remote", "set-url", "origin", cleanURL)

	commit, _ := git(dest, "rev-parse", "HEAD")
	msg, _ := git(dest, "log", "-1", "--pretty=%s")
	res.Commit = strings.TrimSpace(commit)
	res.Ref = branch
	res.Message = strings.TrimSpace(msg)
	return res
}

// sshGitCommand writes the SSH private key (and optional signed certificate) to
// temp files and returns the GIT_SSH_COMMAND value plus the temp paths to clean
// up. An OpenSSH user certificate is presented via `-o CertificateFile` so a key
// signed by a trusted CA authenticates even when its bare public key isn't an
// installed authorized_key.
func sshGitCommand(sshKey, sshCert string) (sshCmd string, files []string) {
	kf, err := os.CreateTemp("", "aui-gitkey-*")
	if err != nil {
		return "", nil
	}
	key := sshKey
	if !strings.HasSuffix(key, "\n") {
		key += "\n"
	}
	_, _ = kf.WriteString(key)
	_ = kf.Chmod(0o600)
	_ = kf.Close()
	files = append(files, kf.Name())
	sshCmd = "ssh -i " + kf.Name()
	if strings.TrimSpace(sshCert) != "" {
		if cf, err := os.CreateTemp("", "aui-gitcert-*.pub"); err == nil {
			cert := sshCert
			if !strings.HasSuffix(cert, "\n") {
				cert += "\n"
			}
			_, _ = cf.WriteString(cert)
			_ = cf.Chmod(0o644)
			_ = cf.Close()
			files = append(files, cf.Name())
			sshCmd += " -o CertificateFile=" + cf.Name()
		}
	}
	sshCmd += " -o IdentitiesOnly=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null"
	return sshCmd, files
}

// gitAuth prepares the environment (SSH key) and authenticated/clean clone URLs
// for a credentialed git operation. cleanup removes any temp key file.
func gitAuth(gitURL, sshKey, sshCert, username, password string) (env []string, cloneURL, cleanURL string, cleanup func()) {
	env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=/bin/true")
	var files []string
	if sshKey != "" {
		if sshCmd, kfiles := sshGitCommand(sshKey, sshCert); sshCmd != "" {
			files = append(files, kfiles...)
			env = append(env, "GIT_SSH_COMMAND="+sshCmd)
		}
	}
	cloneURL, cleanURL = gitURL, gitURL
	if password != "" && (strings.HasPrefix(cloneURL, "http://") || strings.HasPrefix(cloneURL, "https://")) {
		if u, err := url.Parse(cloneURL); err == nil {
			user := username
			if user == "" {
				user = "git"
			}
			u.User = url.UserPassword(user, password)
			cloneURL = u.String()
		}
	}
	cleanup = func() {
		for _, f := range files {
			_ = os.Remove(f)
		}
	}
	return env, cloneURL, cleanURL, cleanup
}

// Commit writes files into the repo checkout, commits them onto a NEW branch and
// pushes it — it deliberately never touches the (often protected) base branch, so
// the change lands as a branch the operator can open a PR/MR from.
func Commit(spec model.GitCommitSpec) model.GitCommitResult {
	defer lockCheckout(spec.RepoID)()

	base := spec.BaseBranch
	if base == "" {
		base = "main"
	}
	if !validRef(base) || !validRef(spec.NewBranch) || !validRemote(spec.GitURL) {
		return model.GitCommitResult{Error: "invalid Git remote or branch"}
	}
	repos, dest, err := checkoutDir(spec.RepoID)
	if err != nil {
		return model.GitCommitResult{Error: err.Error()}
	}
	defer repos.Close()
	var res model.GitCommitResult
	res.Branch = spec.NewBranch

	env, cloneURL, cleanURL, cleanup := gitAuth(spec.GitURL, spec.SSHPrivateKey, spec.SSHCertificate, spec.Username, spec.Password)
	defer cleanup()

	git := func(args ...string) (string, error) {
		cmd := gitCommand(args...)
		cmd.Dir = dest
		cmd.Env = env
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		err := cmd.Run() // run BEFORE reading out — argument order would read it empty
		return out.String(), err
	}
	fail := func(out string, err error) model.GitCommitResult {
		res.Error = strings.TrimSpace(scrub(out, spec.Password))
		if res.Error == "" && err != nil {
			res.Error = err.Error()
		}
		return res
	}

	if _, err := repos.Lstat(filepath.Join(spec.RepoID, ".git")); err != nil {

		c := gitCommand("clone", "--branch", base, "--", cloneURL, dest)
		c.Env = env
		var out bytes.Buffer
		c.Stdout, c.Stderr = &out, &out
		if cerr := c.Run(); cerr != nil {
			return fail(out.String(), cerr)
		}
	}
	defer git("remote", "set-url", "origin", cleanURL)
	if out, err := git("remote", "set-url", "origin", cloneURL); err != nil {
		return fail(out, err)
	}
	_, _ = git("fetch", "--prune", "origin")
	// Start the new branch from the latest base; fall back to a fresh local branch.
	if _, err := git("checkout", "-B", spec.NewBranch, "origin/"+base); err != nil {
		if out2, err2 := git("checkout", "-B", spec.NewBranch); err2 != nil {
			_, _ = git("remote", "set-url", "origin", cleanURL)
			return fail(out2, err2)
		}
	}
	checkout, err := repos.OpenRoot(spec.RepoID)
	if err != nil {
		return fail("", err)
	}
	defer checkout.Close()
	for _, f := range spec.Files {
		if !validEditPath(f.Path) {
			return fail("", errors.New("invalid Git file path"))
		}
		abs := filepath.FromSlash(f.Path)
		if err := checkout.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			res.Error = err.Error()
			return res
		}
		if err := checkout.WriteFile(abs, []byte(f.Content), 0o644); err != nil {
			res.Error = err.Error()
			return res
		}
		if out, err := stageGitFile(dest, env, f.Path); err != nil {
			return fail(string(out), err)
		}
	}
	if _, err := git("diff", "--cached", "--quiet"); err == nil {
		_, _ = git("remote", "set-url", "origin", cleanURL)
		res.Error = "no changes to commit"
		return res
	}
	name := spec.AuthorName
	if name == "" {
		name = "ansible-ui"
	}
	email := spec.AuthorEmail
	if email == "" {
		email = "ansible-ui@local"
	}
	if out, err := commitGitChanges(dest, env, name, email, spec.Message); err != nil {
		_, _ = git("remote", "set-url", "origin", cleanURL)
		return fail(out, err)
	}
	if out, err := git("push", "origin", "HEAD:refs/heads/"+spec.NewBranch); err != nil {
		_, _ = git("remote", "set-url", "origin", cleanURL)
		return fail(out, err)
	}
	_, _ = git("remote", "set-url", "origin", cleanURL) // scrub credentials from .git/config
	commit, _ := git("rev-parse", "HEAD")
	res.Commit = strings.TrimSpace(commit)
	res.Pushed = true
	return res
}

// scrub removes a secret from text before returning it to a caller/log.
func scrub(s, secret string) string {
	if secret == "" {
		return s
	}
	return strings.ReplaceAll(s, secret, "***")
}

var (
	checkoutID = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]*$")
	branchName = regexp.MustCompile("^[A-Za-z0-9_][A-Za-z0-9_./+-]*$")
	scpRemote  = regexp.MustCompile("^[A-Za-z0-9_][A-Za-z0-9_.-]*@[A-Za-z0-9][A-Za-z0-9.-]*:[A-Za-z0-9_./+-]+$")
)

func validRef(ref string) bool {
	if !branchName.MatchString(ref) || strings.Contains(ref, "..") || strings.HasSuffix(ref, ".") {
		return false
	}
	for _, part := range strings.Split(ref, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

func validRemote(remote string) bool {
	if scpRemote.MatchString(remote) {
		return true
	}
	u, err := url.Parse(remote)
	if err != nil || u.Hostname() == "" || strings.HasPrefix(u.Hostname(), "-") || u.Path == "" {
		return false
	}
	switch u.Scheme {
	case "http", "https", "ssh":
		return true
	}
	return false
}

func validEditPath(name string) bool {
	if !filepath.IsLocal(name) || strings.ContainsAny(name, "\\\x00") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == ".." || part == "." || strings.EqualFold(part, ".git") {
			return false
		}
	}
	return true
}

func checkoutDir(id string) (*os.Root, string, error) {
	if !checkoutID.MatchString(id) {
		return nil, "", errors.New("invalid repository ID")
	}
	if err := os.MkdirAll(reposRoot(), 0755); err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(reposRoot())
	if err != nil {
		return nil, "", err
	}
	for _, name := range []string{id, filepath.Join(id, ".git")} {
		st, err := root.Lstat(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !st.IsDir() {
			root.Close()
			return nil, "", errors.New("invalid checkout directory")
		}
	}
	return root, filepath.Join(root.Name(), id), nil
}

func gitCommand(args ...string) *exec.Cmd {
	return exec.Command("git", append([]string{"--literal-pathspecs", "-c", "core.hooksPath=/dev/null", "-c", "protocol.allow=never", "-c", "protocol.https.allow=always", "-c", "protocol.http.allow=always", "-c", "protocol.ssh.allow=always"}, args...)...)
}

func stageGitFile(dir string, env []string, name string) ([]byte, error) {
	if !validEditPath(name) {
		return nil, errors.New("invalid Git file path")
	}
	stage := gitCommand("add", "--pathspec-from-file=-", "--pathspec-file-nul")
	stage.Dir, stage.Env = dir, env
	stage.Stdin = strings.NewReader(name + "\x00")
	return stage.CombinedOutput()
}

func commitGitChanges(dir string, env []string, name, email, message string) (string, error) {
	if strings.ContainsAny(name+email, "\r\n\x00") || strings.ContainsRune(message, 0) {
		return "", errors.New("invalid Git commit metadata")
	}
	cmd := gitCommand("commit", "-F", "-")
	cmd.Dir = dir
	cmd.Env = append(env, "GIT_AUTHOR_NAME="+name, "GIT_AUTHOR_EMAIL="+email,
		"GIT_COMMITTER_NAME="+name, "GIT_COMMITTER_EMAIL="+email)
	cmd.Stdin = strings.NewReader(message)
	out, err := cmd.CombinedOutput()
	return string(out), err
}
