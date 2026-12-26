package appcmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

var errChangelogNoSections = errors.New("no version sections found")

var (
	changelogHTMLCommentPattern    = regexp.MustCompile(`(?s)<!--.*?-->`)
	changelogAnyHeadingPattern     = regexp.MustCompile(`^(#{1,6})\s+`)
	changelogBracketPattern        = regexp.MustCompile(`[\[【]([^\]】]+)[\]】]`)
	changelogDatePattern           = regexp.MustCompile(`\b(\d{4}-\d{2}-\d{2})\b`)
	changelogVersionPattern        = regexp.MustCompile(`^\d+(?:\.\d+)*(?:[-+][0-9A-Za-z.\-+]+)?$`)
	changelogBareVersionPattern    = regexp.MustCompile(`^[vV]?\d+(?:\.\d+)*(?:[-+][0-9A-Za-z.\-+]+)?`)
	changelogVersionLabelPattern   = regexp.MustCompile(`(?i)^(?:version|release)[\s:\-]+`)
	changelogLinkPattern           = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	changelogLinkRefPattern        = regexp.MustCompile(`^\[[^\]]+\]:`)
	changelogHorizontalRulePattern = regexp.MustCompile(`^(?:-{3,}|\*{3,}|_{3,})\s*$`)
)

type changelogSection struct {
	Version    string
	Date       string
	Unreleased bool
	Line       int
	Content    int
}

func changelogCommand() *cli.Command {
	return &cli.Command{
		Name:  "changelog",
		Usage: "validate changelog release state",
		Commands: []*cli.Command{
			{
				Name:      "check",
				Usage:     "check that the changelog is ready to release a version",
				ArgsUsage: "<version>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "cwd", Value: "."},
					&cli.StringFlag{Name: "file", Value: "CHANGELOG.md"},
					&cli.BoolFlag{Name: "require", Usage: "fail when the changelog is missing or has no version sections"},
				},
				Action: changelogCheckAction,
			},
		},
		Action: showSubcommandHelpAction,
	}
}

func changelogCheckAction(ctx context.Context, cmd *cli.Command) error {
	version := strings.TrimSpace(cmd.Args().First())
	if version == "" {
		return errors.New("changelog check requires a version")
	}

	cwd := utilAbsPath(cmd.String("cwd"))
	file := cmd.String("file")
	path := file
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, file)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if cmd.Bool("require") {
				return fmt.Errorf("changelog file not found: %s", path)
			}
			_, werr := fmt.Fprintf(cmd.ErrWriter, "changelog file not found, skipping check: %s (use --require to enforce)\n", path)
			return werr
		}
		return err
	}

	err = checkChangelog(string(content), version)
	if errors.Is(err, errChangelogNoSections) {
		if cmd.Bool("require") {
			return fmt.Errorf("%s: %w", file, err)
		}
		_, werr := fmt.Fprintf(cmd.ErrWriter, "changelog has no version sections, skipping check: %s (use --require to enforce)\n", path)
		return werr
	}
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return nil
}

func checkChangelog(content string, target string) error {
	target = normalizeChangelogVersion(target)
	if target == "" {
		return errors.New("changelog check requires a version")
	}
	if !changelogVersionPattern.MatchString(target) {
		return fmt.Errorf("invalid version: %s", target)
	}

	sections := parseChangelog(content)
	if len(sections) == 0 {
		return errChangelogNoSections
	}
	released := make([]changelogSection, 0, len(sections))
	for _, section := range sections {
		if section.Version != "" {
			released = append(released, section)
		}
	}
	if len(released) == 0 {
		return fmt.Errorf("no released version sections found; add \"## [%s] - YYYY-MM-DD\" and move entries out of [Unreleased]", target)
	}

	latest := released[0]
	if latest.Version != target {
		for _, section := range released {
			if section.Version == target {
				return fmt.Errorf("version %s is not the latest released section (latest %s%s); move the %s section above %s", target, latest.Version, changelogLineAt(latest.Line), target, latest.Version)
			}
		}
		return fmt.Errorf("latest released version is %s%s, expected %s; add a \"## [%s]\" section above %s", latest.Version, changelogLineAt(latest.Line), target, target, latest.Version)
	}

	matches := 0
	firstMatchLine := 0
	for _, section := range released {
		if section.Version == target {
			matches++
			if firstMatchLine == 0 {
				firstMatchLine = section.Line
			}
		}
	}
	if matches > 1 {
		return fmt.Errorf("duplicate released sections for version %s (first%s)", target, changelogLineAt(firstMatchLine))
	}
	for index := 1; index < len(released); index++ {
		if compareChangelogVersions(released[index-1].Version, released[index].Version) <= 0 {
			return fmt.Errorf(
				"released versions are not in descending order: %s%s appears after %s%s",
				released[index].Version,
				changelogLineAt(released[index].Line),
				released[index-1].Version,
				changelogLineAt(released[index-1].Line),
			)
		}
	}
	if latest.Content == 0 {
		return fmt.Errorf("released section for version %s%s is empty; add at least one changelog entry", target, changelogLineAt(latest.Line))
	}
	if latest.Date != "" {
		date, err := time.Parse("2006-01-02", latest.Date)
		if err != nil {
			return fmt.Errorf("release date for version %s%s is invalid: %s", target, changelogLineAt(latest.Line), latest.Date)
		}
		today, err := time.Parse("2006-01-02", utilShanghaiDate("2006-01-02"))
		if err == nil && date.After(today) {
			return fmt.Errorf("release date for version %s%s is in the future: %s", target, changelogLineAt(latest.Line), latest.Date)
		}
	}
	return nil
}

func changelogLineAt(line int) string {
	if line <= 0 {
		return ""
	}
	return fmt.Sprintf(" at line %d", line)
}

func compareChangelogVersions(left string, right string) int {
	leftCore, leftPre := splitChangelogVersion(left)
	rightCore, rightPre := splitChangelogVersion(right)
	leftParts := strings.Split(leftCore, ".")
	rightParts := strings.Split(rightCore, ".")
	for index := 0; index < len(leftParts) || index < len(rightParts); index++ {
		var leftValue, rightValue int
		if index < len(leftParts) {
			leftValue, _ = strconv.Atoi(leftParts[index])
		}
		if index < len(rightParts) {
			rightValue, _ = strconv.Atoi(rightParts[index])
		}
		if leftValue != rightValue {
			return leftValue - rightValue
		}
	}
	if leftPre == "" && rightPre != "" {
		return 1
	}
	if leftPre != "" && rightPre == "" {
		return -1
	}
	return strings.Compare(leftPre, rightPre)
}

func splitChangelogVersion(value string) (core string, prerelease string) {
	if index := strings.IndexByte(value, '+'); index >= 0 {
		value = value[:index]
	}
	if index := strings.IndexByte(value, '-'); index >= 0 {
		return value[:index], value[index+1:]
	}
	return value, ""
}

func parseChangelog(content string) []changelogSection {
	content = strings.TrimPrefix(content, "\ufeff")
	content = changelogStripHTMLComments(content)
	lines := strings.Split(content, "\n")
	sections := make([]changelogSection, 0)
	var current *changelogSection
	inFence := false

	appendSection := func() {
		if current != nil {
			sections = append(sections, *current)
			current = nil
		}
	}

	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			if current != nil && trimmed != "" {
				current.Content++
			}
			continue
		}

		if match := changelogAnyHeadingPattern.FindStringSubmatch(line); match != nil {
			level := len(match[1])
			if level <= 2 {
				appendSection()
				if level == 2 {
					text := strings.TrimSpace(strings.TrimPrefix(line, "##"))
					version, date, unreleased := parseChangelogHeading(text)
					if version != "" || unreleased {
						current = &changelogSection{
							Version:    version,
							Date:       date,
							Unreleased: unreleased,
							Line:       index + 1,
						}
					}
				}
			}
			continue
		}
		if current == nil {
			continue
		}
		if changelogIsContentLine(trimmed) {
			current.Content++
		}
	}
	appendSection()
	return sections
}

func parseChangelogHeading(text string) (version string, date string, unreleased bool) {
	text = changelogLinkPattern.ReplaceAllString(text, "$1")
	if match := changelogDatePattern.FindStringSubmatch(text); match != nil {
		date = match[1]
	}
	if match := changelogBracketPattern.FindStringSubmatch(text); match != nil {
		token := normalizeChangelogVersion(match[1])
		if changelogIsUnreleasedToken(token) {
			return "", date, true
		}
		if changelogVersionPattern.MatchString(token) {
			return token, date, false
		}
		return "", date, false
	}

	trimmed := strings.TrimSpace(text)
	if changelogIsUnreleasedToken(trimmed) {
		return "", date, true
	}
	trimmed = changelogVersionLabelPattern.ReplaceAllString(trimmed, "")
	token := changelogBareVersionPattern.FindString(trimmed)
	if token == "" {
		return "", date, false
	}
	token = normalizeChangelogVersion(token)
	if changelogVersionPattern.MatchString(token) {
		return token, date, false
	}
	return "", date, false
}

func normalizeChangelogVersion(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "[]【】`\"'")
	if len(value) > 1 && (value[0] == 'v' || value[0] == 'V') {
		value = value[1:]
	}
	return value
}

func changelogIsUnreleasedToken(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return value == "unreleased" ||
		value == "未发布" ||
		strings.HasPrefix(value, "unreleased") ||
		strings.HasPrefix(value, "未发布")
}

func changelogIsContentLine(trimmed string) bool {
	if trimmed == "" {
		return false
	}
	if changelogAnyHeadingPattern.MatchString(trimmed) {
		return false
	}
	if changelogHorizontalRulePattern.MatchString(trimmed) {
		return false
	}
	if changelogLinkRefPattern.MatchString(trimmed) {
		return false
	}
	return true
}

func changelogStripHTMLComments(content string) string {
	return changelogHTMLCommentPattern.ReplaceAllStringFunc(content, func(match string) string {
		return strings.Map(func(r rune) rune {
			if r == '\n' {
				return '\n'
			}
			return ' '
		}, match)
	})
}
