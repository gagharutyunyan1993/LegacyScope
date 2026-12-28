package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The modes of the workflow, with the names that a person selects there.
const (
	rehearsal = "Rehearsal"         // accepts a development version
	candidate = "Release candidate" // the files can be published
)

// command carries out one of the commands of the workflow release.yml. They
// change nothing and write only to out.
func (r release) command(args []string, out io.Writer) error {
	name := args[0]
	var in run
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard) // the error says enough
	switch name {
	case "check", "summary":
		flags.StringVar(&in.mode, "mode", "", "")
		flags.StringVar(&in.tag, "tag", "", "")
	case "builds", "compare":
	default:
		return fmt.Errorf("unknown command %q", name)
	}
	if name == "summary" {
		flags.StringVar(&in.commit, "commit", "", "")
		flags.StringVar(&in.ci, "ci", "", "")
		flags.StringVar(&in.extended, "extended", "", "")
		flags.StringVar(&in.proofs, "proofs", "", "")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	if name == "check" {
		if flags.NArg() > 0 {
			return fmt.Errorf("check: unexpected argument %q", flags.Arg(0))
		}
		artifact, err := r.check(in.mode, in.tag)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "version=%s\nname=%s\n", r.version, artifact)
		return err
	}
	if name == "builds" {
		if err := checkBuilds(flags.Args()); err != nil {
			return fmt.Errorf("builds: %w", err)
		}
		_, err := fmt.Fprintf(out, "Two builds: %s and %s\n", flags.Arg(0), flags.Arg(1))
		return err
	}
	if flags.NArg() != 2 {
		return fmt.Errorf("%s: two directories with the files of a release are necessary", name)
	}
	in.first, in.second = flags.Arg(0), flags.Arg(1)
	if name == "compare" {
		files, err := r.compare(in.first, in.second)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "%sThe same bytes in all %d files\n", files.checksums(), len(files))
		return err
	}
	text, err := r.summary(in)
	if err != nil {
		return err
	}
	_, err = io.WriteString(out, text)
	return err
}

// check makes sure that this version can be built in this mode. The result is
// the name of the artifact with the finished files.
func (r release) check(mode, tag string) (string, error) {
	changelog, err := os.ReadFile(filepath.Join(r.root, "CHANGELOG.md"))
	if err != nil {
		return "", err
	}
	return checkVersion(r.version, mode, tag, string(changelog))
}

var versionFormat = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-dev)?$`)

func checkVersion(version, mode, tag, changelog string) (string, error) {
	if !versionFormat.MatchString(version) {
		return "", fmt.Errorf("the version %q does not have the form X.Y.Z or X.Y.Z-dev", version)
	}
	switch mode {
	case rehearsal:
		return "legacyscope-rehearsal-" + version, nil
	case candidate:
	default:
		return "", fmt.Errorf("the mode %q is unknown", mode)
	}
	var problems []error
	if strings.HasSuffix(version, "-dev") {
		problems = append(problems, fmt.Errorf("%q is a development version", version))
	}
	if want := "v" + version; tag != "" && tag != want {
		problems = append(problems, fmt.Errorf("the tag is %q instead of %q", tag, want))
	}
	problems = append(problems, checkChangelog(version, changelog))
	if err := errors.Join(problems...); err != nil {
		return "", err
	}
	return "legacyscope-release-" + version, nil
}

var artifactID = regexp.MustCompile(`^[1-9][0-9]*$`)

// checkBuilds makes sure that GitHub has given two different numbers to the
// files of the two builds. Otherwise the workflow would load the files of one
// build twice, and compare them with themselves.
func checkBuilds(ids []string) error {
	if len(ids) != 2 {
		return fmt.Errorf("the numbers of two artifacts are necessary, got %d", len(ids))
	}
	for _, id := range ids {
		if !artifactID.MatchString(id) {
			return fmt.Errorf("%q is not the number of an artifact", id)
		}
	}
	if ids[0] == ids[1] {
		return fmt.Errorf("both builds have the number %s", ids[0])
	}
	return nil
}

// compare makes sure that two different directories contain the same complete
// release, byte for byte.
func (r release) compare(first, second string) (bundle, error) {
	if err := checkDifferent(first, second); err != nil {
		return nil, err
	}
	var problems []error
	var files bundle
	for _, dir := range []string{first, second} {
		found, err := r.inspect(dir)
		if err == nil && found == nil {
			err = errors.New("it contains no release")
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", dir, err))
		}
		files = found
	}
	if err := errors.Join(problems...); err != nil {
		return nil, err
	}
	for _, name := range r.fileNames() {
		a, err := os.ReadFile(filepath.Join(first, name))
		if err != nil {
			return nil, err
		}
		b, err := os.ReadFile(filepath.Join(second, name))
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(a, b) {
			problems = append(problems, fmt.Errorf("%s is different in the two builds", name))
		}
	}
	if err := errors.Join(problems...); err != nil {
		return nil, err
	}
	return files, nil
}

// checkDifferent makes sure that two paths do not lead to the same directory,
// however they are written. A missing directory is not its concern.
func checkDifferent(first, second string) error {
	var infos []fs.FileInfo
	for _, dir := range []string{first, second} {
		info, err := os.Lstat(dir) // inspect accepts no link
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err == nil && !os.SameFile(info, info) {
			err = fmt.Errorf("cannot identify %s", dir) // SameFile hides its errors
		}
		if err != nil {
			return err
		}
		infos = append(infos, info)
	}
	if os.SameFile(infos[0], infos[1]) {
		return fmt.Errorf("%s and %s are the same directory, and not two builds", first, second)
	}
	return nil
}

// proof is written by TestNativeArtifact after it has started a program and
// all of its checks have passed.
type proof struct {
	Platform string
	SHA256   string // of the archive that contains the program
	Go       string // the version that has compiled the program
}

func (p platform) proofFile() string { return p.os + "_" + p.arch + ".json" }

// isRequired reports whether a release needs a proof for this platform. The
// workflow has computers for the others as well, but they may be left out if
// GitHub does not offer them any more.
func (p platform) isRequired() bool { return p.arch == "amd64" }

// run describes one run of the workflow.
type run struct {
	mode, tag, commit string
	ci, extended      string // "job=result" for every job, separated by spaces
	proofs            string // the directory with the proofs
	first, second     string // the directories with the two builds, the first one was started
}

// summary checks everything that the workflow has collected and describes it.
// There is no text if anything is missing, so nothing can be kept then.
func (r release) summary(in run) (string, error) {
	artifact, versionErr := r.check(in.mode, in.tag)
	var commitErr error
	if in.commit == "" {
		commitErr = errors.New("the commit is not known")
	}
	ciErr := checkResults("CI", ciJobs, in.ci)
	extendedErr := checkResults("Extended CI", extendedJobs, in.extended)
	files, err := r.compare(in.first, in.second)
	if err := errors.Join(versionErr, commitErr, ciErr, extendedErr, err); err != nil {
		return "", err
	}
	started, compiler, err := r.started(in.proofs, files)
	if err != nil {
		return "", err
	}

	var out strings.Builder
	fmt.Fprintf(&out, "# LegacyScope %s: %s\n\n", r.version, strings.ToLower(in.mode))
	tag := in.tag
	if in.mode == candidate {
		fmt.Fprintf(&out, "Nothing was published. The files are in the artifact `%s`; `docs/release.md` describes the next steps.\n", artifact)
		if tag == "" {
			tag = "None"
		}
	} else {
		fmt.Fprintf(&out, "**This is no release.** Do not publish these files. They are in the artifact `%s`.\n", artifact)
		tag = "Not checked"
	}
	fmt.Fprintf(&out, "\n| | |\n|---|---|\n| Version | %s |\n| Tag | %s |\n| Commit | %s |\n| Go | %s |\n", r.version, tag, in.commit, compiler)
	fmt.Fprintf(&out, "| Builds on Linux and Windows | The same bytes in all %d files |\n", len(files))
	fmt.Fprintf(&out, "| CI | %d jobs passed: %s |\n", len(ciJobs), strings.Join(ciJobs, ", "))
	fmt.Fprintf(&out, "| Extended CI | %d jobs passed: %s |\n", len(extendedJobs), strings.Join(extendedJobs, ", "))
	out.WriteString("\n## Platforms\n\n| Archive for | Program |\n|---|---|\n")
	for _, p := range platforms {
		state := "**Inspected only**"
		if started[p] {
			state = "Started"
		}
		fmt.Fprintf(&out, "| %s | %s |\n", p, state)
	}
	fmt.Fprintf(&out, "\n## SHA-256\n\n```text\n%s%x  %s\n```\n", files.checksums(), files[checksumsFile], checksumsFile)
	return out.String(), nil
}

// The jobs of the two workflows that a release needs. TestJobsOfWorkflows
// compares them with the files of the workflows.
var (
	ciJobs       = []string{"backend-linux", "backend-windows", "backend-32-bit", "explorer", "browser"}
	extendedJobs = []string{"race", "integration-linux", "integration-windows", "integration-explorer", "fuzz", "performance"}
)

// checkResults makes sure that every job of a workflow is in the results
// exactly once, and that it has passed. A job that was skipped or left out does
// not make a workflow fail, so its absence must be noticed here.
func checkResults(workflow string, jobs []string, results string) error {
	var problems []error
	complain := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf(workflow+": "+format, args...))
	}
	seen := map[string]int{}
	for _, result := range strings.Fields(results) {
		job, status, _ := strings.Cut(result, "=")
		if !slices.Contains(jobs, job) {
			complain("%q belongs to no job", result)
			continue
		}
		seen[job]++
		if status != "success" {
			complain("%s", result)
		}
	}
	for _, job := range jobs {
		if seen[job] == 0 {
			complain("%s is missing", job)
		} else if seen[job] > 1 {
			complain("%s is repeated", job)
		}
	}
	return errors.Join(problems...)
}

// started reads the proofs. They must belong to these files, and all programs
// must come from the same version of Go.
func (r release) started(dir string, files bundle) (started map[platform]bool, compiler string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, "", err
	}
	started = map[platform]bool{}
	var problems []error
	var compilers []string
	for _, entry := range entries {
		name := entry.Name()
		i := slices.IndexFunc(platforms, func(p platform) bool { return p.proofFile() == name })
		if i < 0 {
			problems = append(problems, fmt.Errorf("%q in %s is no proof for a platform", name, dir))
			continue
		}
		p := platforms[i]
		var content proof
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err == nil {
			err = json.Unmarshal(data, &content)
		}
		switch {
		case err != nil:
		case content.Platform != p.String():
			err = fmt.Errorf("it belongs to %q", content.Platform)
		case content.SHA256 != fmt.Sprintf("%x", files[r.archiveName(p)]):
			err = errors.New("another archive was started")
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", name, err))
		}
		started[p] = true
		compilers = append(compilers, content.Go)
	}
	for _, p := range platforms {
		if p.isRequired() && !started[p] {
			problems = append(problems, fmt.Errorf("the program for %s was not started", p))
		}
	}
	if err := errors.Join(problems...); err != nil {
		return nil, "", err
	}
	slices.Sort(compilers)
	if compilers = slices.Compact(compilers); len(compilers) != 1 || compilers[0] == "" {
		return nil, "", fmt.Errorf("the programs come from different versions of Go: %q", compilers)
	}
	return started, compilers[0], nil
}
