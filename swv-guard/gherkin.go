package main

import (
	"bytes"
	"strconv"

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

	var out []found

	add := func(s *messages.Scenario, inherited []string) {
		tags := append(append([]string{}, inherited...), tagNames(s.Tags)...)
		out = append(out, found{
			Name:     s.Name,
			Line:     int(s.Location.Line),
			Disabled: disabledTag(tags),
			Empty:    len(s.Steps) == 0,
		})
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
