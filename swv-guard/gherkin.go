package main

import (
	"bytes"
	"strconv"
	"strings"

	gherkin "github.com/cucumber/gherkin/go/v42"
	messages "github.com/cucumber/messages/go/v34"
)

// extractGherkin lists the scenarios and scenario outlines of a feature file,
// in any language the file declares with "# language:".
func extractGherkin(src []byte) ([]found, error) {
	id := 0

	doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(src), func() string {
		id++

		return strconv.Itoa(id)
	})
	if err != nil {
		return nil, err
	}

	if doc.Feature == nil {
		return nil, nil
	}

	featureTags := tagNames(doc.Feature.Tags)
	outlineKeywords := outlineKeywordsOf(doc.Feature.Language)

	var out []found

	add := func(s *messages.Scenario, inherited []string) {
		tags := append(append([]string{}, inherited...), tagNames(s.Tags)...)
		f := found{
			Name:     s.Name,
			Line:     int(s.Location.Line),
			Disabled: disabledTag(tags),
			Empty:    len(s.Steps) == 0,
		}

		// An outline runs once per example row: without rows it runs zero
		// times, however many steps it has.
		if len(s.Examples) > 0 || outlineKeywords[strings.TrimSpace(s.Keyword)] {
			rows, disabledRows := 0, 0

			for _, ex := range s.Examples {
				if disabledTag(append(append([]string{}, tags...), tagNames(ex.Tags)...)) != "" {
					disabledRows += len(ex.TableBody)
				} else {
					rows += len(ex.TableBody)
				}
			}

			switch {
			case rows > 0:
			case disabledRows > 0 && f.Disabled == "":
				f.Disabled = "all example rows are in disabled Examples blocks"
			default:
				f.Empty = true
			}
		}

		out = append(out, f)
	}

	for _, child := range doc.Feature.Children {
		switch {
		case child.Scenario != nil:
			add(child.Scenario, featureTags)
		case child.Rule != nil:
			ruleTags := append(append([]string{}, featureTags...), tagNames(child.Rule.Tags)...)

			for _, rc := range child.Rule.Children {
				if rc.Scenario != nil {
					add(rc.Scenario, ruleTags)
				}
			}
		}
	}

	return out, nil
}

func tagNames(tags []*messages.Tag) []string {
	names := make([]string, 0, len(tags))
	for _, t := range tags {
		names = append(names, t.Name)
	}

	return names
}

// outlineKeywordsOf returns the "Scenario Outline" keywords of a Gherkin
// language, to recognise an outline that lost all its Examples blocks.
func outlineKeywordsOf(language string) map[string]bool {
	kw := map[string]bool{}

	d := gherkin.DialectsBuiltin().GetDialect(language)
	if d == nil {
		d = gherkin.DialectsBuiltin().GetDialect(gherkin.DefaultDialect)
	}

	for _, k := range d.ScenarioOutlineKeywords() {
		kw[strings.TrimSpace(k)] = true
	}

	return kw
}
