package appcmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func utilWriteChangelog(t *testing.T, content string) string {
	t.Helper()
	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, "CHANGELOG.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return cwd
}

func utilChangelogCheck(t *testing.T, cwd string, version string, extra ...string) (string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := New()
	cmd.Writer = &stdout
	cmd.ErrWriter = &stderr
	args := []string{"251207-task-remote", "changelog", "check", "--cwd", cwd}
	args = append(args, extra...)
	args = append(args, version)
	err := cmd.Run(context.Background(), args)
	return stdout.String() + stderr.String(), err
}

func TestChangelogCheckAcceptsLatestReleasedVersion(t *testing.T) {
	cwd := utilWriteChangelog(t, `# Changelog

## [Unreleased]

### Added

- 进行中的工作

## [0.7.261226] - 2026-12-26

### Added

- 新功能

## [0.6.261225] - 2026-12-25

### Fixed

- 旧修复
`)
	if _, err := utilChangelogCheck(t, cwd, "v0.7.261226"); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
}

func TestChangelogCheckSupportsCommonHeadingFormats(t *testing.T) {
	cases := []struct {
		name    string
		heading string
		version string
	}{
		{
			name:    "bracket with v and link",
			heading: "## [v1.3.11](https://example.com/compare/v1.3.10...v1.3.11) (2025-01-19)",
			version: "1.3.11",
		},
		{
			name:    "bare with date",
			heading: "## 0.8.0 - 2026-12-26",
			version: "v0.8.0",
		},
		{
			name:    "version label",
			heading: "## Version 0.9.0 - 2026-12-26",
			version: "0.9.0",
		},
		{
			name:    "version label with colon",
			heading: "## Version: 0.9.1 - 2026-12-26",
			version: "0.9.1",
		},
		{
			name:    "full-width brackets",
			heading: "## 【0.9.2】 - 2026-12-26",
			version: "0.9.2",
		},
		{
			name:    "bare with note",
			heading: "## v2.0.0 (当前版本)",
			version: "2.0.0",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			content := "# Changelog\n\n" + tc.heading + "\n\n### Added\n\n- entry\n"
			cwd := utilWriteChangelog(t, content)
			if _, err := utilChangelogCheck(t, cwd, tc.version); err != nil {
				t.Fatalf("expected success, got %v", err)
			}
		})
	}
}

func TestChangelogCheckRejectsStaleChangelog(t *testing.T) {
	cwd := utilWriteChangelog(t, `# Changelog

## [Unreleased]

### Changed

- 进行中的工作

## [0.5.261224] - 2026-12-24

### Changed

- 已发布内容
`)
	_, err := utilChangelogCheck(t, cwd, "v0.7.261226")
	if err == nil {
		t.Fatal("expected error for stale changelog")
	}
	if !strings.Contains(err.Error(), "latest released version is 0.5.261224") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestChangelogCheckRejectsVersionThatIsNotLatest(t *testing.T) {
	cwd := utilWriteChangelog(t, `# Changelog

## [0.8.0] - 2026-12-26

### Added

- 新版本

## [0.7.261226] - 2026-12-25

### Added

- 旧版本
`)
	_, err := utilChangelogCheck(t, cwd, "v0.7.261226")
	if err == nil || !strings.Contains(err.Error(), "not the latest released section") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestChangelogCheckRejectsUnreleasedOnly(t *testing.T) {
	cwd := utilWriteChangelog(t, `# Changelog

## [Unreleased]

### Added

- 初始版本
`)
	_, err := utilChangelogCheck(t, cwd, "v0.1.0")
	if err == nil || !strings.Contains(err.Error(), "no released version sections") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestChangelogCheckRejectsEmptySection(t *testing.T) {
	cwd := utilWriteChangelog(t, `# Changelog

## [0.7.261226] - 2026-12-26

### Added

## [0.6.261225] - 2026-12-25

### Added

- 旧内容
`)
	_, err := utilChangelogCheck(t, cwd, "v0.7.261226")
	if err == nil || !strings.Contains(err.Error(), "is empty") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestChangelogCheckRejectsDuplicateSections(t *testing.T) {
	cwd := utilWriteChangelog(t, `# Changelog

## [0.7.261226] - 2026-12-26

### Added

- 新内容

## [0.7.261226] - 2026-12-26

### Fixed

- 重复内容
`)
	_, err := utilChangelogCheck(t, cwd, "v0.7.261226")
	if err == nil || !strings.Contains(err.Error(), "duplicate released sections") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestChangelogCheckRejectsOutOfOrderVersions(t *testing.T) {
	cwd := utilWriteChangelog(t, `# Changelog

## [0.7.261226] - 2026-12-26

### Added

- 新内容

## [0.8.0] - 2026-12-25

### Added

- 更高版本
`)
	_, err := utilChangelogCheck(t, cwd, "v0.7.261226")
	if err == nil || !strings.Contains(err.Error(), "not in descending order") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestChangelogCheckRejectsInvalidDate(t *testing.T) {
	cwd := utilWriteChangelog(t, `# Changelog

## [0.7.261226] - 2026-13-01

### Added

- 新内容
`)
	_, err := utilChangelogCheck(t, cwd, "v0.7.261226")
	if err == nil || !strings.Contains(err.Error(), "release date") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestChangelogCheckRejectsFutureDate(t *testing.T) {
	cwd := utilWriteChangelog(t, `# Changelog

## [0.7.261226] - 2999-01-01

### Added

- 新内容
`)
	_, err := utilChangelogCheck(t, cwd, "v0.7.261226")
	if err == nil || !strings.Contains(err.Error(), "in the future") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestChangelogCheckIgnoresCommentedHeadings(t *testing.T) {
	cwd := utilWriteChangelog(t, `# Changelog

<!-- ## [0.8.0] - 2026-12-26 -->

## [0.7.261226] - 2026-12-26

### Added

- 新内容
`)
	if _, err := utilChangelogCheck(t, cwd, "v0.7.261226"); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
}

func TestChangelogCheckIgnoresHeadingsInsideCodeFences(t *testing.T) {
	content := "# Changelog\n\n" +
		"## [0.7.261226] - 2026-12-26\n\n" +
		"### Added\n\n" +
		"- 新内容\n\n" +
		"```text\n" +
		"## [0.8.0] - 2026-12-26\n" +
		"```\n"
	cwd := utilWriteChangelog(t, content)
	if _, err := utilChangelogCheck(t, cwd, "v0.7.261226"); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
}

func TestChangelogCheckMissingFileSkipsAndRequireFails(t *testing.T) {
	cwd := t.TempDir()
	output, err := utilChangelogCheck(t, cwd, "v0.7.261226")
	if err != nil {
		t.Fatalf("expected missing changelog to be skipped, got %v", err)
	}
	if !strings.Contains(output, "not found") {
		t.Fatalf("expected warning output, got %q", output)
	}

	if _, err := utilChangelogCheck(t, cwd, "v0.7.261226", "--require"); err == nil {
		t.Fatal("expected --require to fail for missing changelog")
	}
}

func TestChangelogCheckSkipsPlaceholderWithoutSections(t *testing.T) {
	cwd := utilWriteChangelog(t, "# 更新日志\n")
	output, err := utilChangelogCheck(t, cwd, "v0.7.261226")
	if err != nil {
		t.Fatalf("expected placeholder changelog to be skipped, got %v", err)
	}
	if !strings.Contains(output, "no version sections") {
		t.Fatalf("expected warning output, got %q", output)
	}

	if _, err := utilChangelogCheck(t, cwd, "v0.7.261226", "--require"); err == nil {
		t.Fatal("expected --require to fail for placeholder changelog")
	}
}

func TestChangelogCheckSkipsNonVersionHeadings(t *testing.T) {
	cwd := utilWriteChangelog(t, "# Changelog\n\n## 历史版本\n\n- 旧内容\n")
	output, err := utilChangelogCheck(t, cwd, "v0.7.261226")
	if err != nil {
		t.Fatalf("expected non-version headings to be skipped, got %v", err)
	}
	if !strings.Contains(output, "no version sections") {
		t.Fatalf("expected warning output, got %q", output)
	}
}

func TestChangelogCheckUsesHeadingDateInsteadOfLinkDate(t *testing.T) {
	content := "# Changelog\n\n" +
		"## [v0.7.261226](https://example.com/2999-01-01/compare) (2020-01-01)\n\n" +
		"### Added\n\n- entry\n"
	cwd := utilWriteChangelog(t, content)
	if _, err := utilChangelogCheck(t, cwd, "v0.7.261226"); err != nil {
		t.Fatalf("expected heading date to win over link date, got %v", err)
	}
}

func TestChangelogCheckCustomFile(t *testing.T) {
	cwd := t.TempDir()
	docs := filepath.Join(cwd, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "# Changelog\n\n## [0.7.261226] - 2026-12-26\n\n### Added\n\n- 新内容\n"
	if err := os.WriteFile(filepath.Join(docs, "CHANGELOG.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := utilChangelogCheck(t, cwd, "v0.7.261226", "--file", "docs/CHANGELOG.md"); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
}

func TestChangelogCheckRequiresVersion(t *testing.T) {
	cwd := t.TempDir()
	if _, err := utilChangelogCheck(t, cwd, ""); err == nil {
		t.Fatal("expected error for empty version")
	}
}
