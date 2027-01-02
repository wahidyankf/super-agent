package unit_test

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// giveSources keeps a catalog of sources as the catalog to build. err is the failure to build one of the sources.
func (w *world) giveSources(sources []contract.Source, err error) error {
	if err != nil {
		return err
	}
	w.give("catalog to build", buildCatalog(func() (any, bool, error) {
		catalog, err := contract.NewCatalog(sources)
		return catalog, len(catalog.All()) == 0, err
	}))
	return nil
}

// giveCatalog keeps the catalog of the sources of the texts, and fails when the catalog is refused.
func (w *world) giveCatalog(specs ...sourceSpec) error {
	sources, err := sourcesOf(specs...)
	if err != nil {
		return err
	}
	catalog, err := contract.NewCatalog(sources)
	if err != nil {
		return fmt.Errorf("catalog: %w", err)
	}
	w.give("catalog", catalog)
	return nil
}

// numberedOutlineSpecs returns count outline sources with distinct IDs and distinct credential names on one host.
func numberedOutlineSpecs(count int) []sourceSpec {
	specs := make([]sourceSpec, 0, count)
	for i := 1; i <= count; i++ {
		spec := outlineSpec(fmt.Sprintf("src-%02d", i))
		spec.credential = fmt.Sprintf("OUTLINE_KEY_%02d_API_KEY", i)
		specs = append(specs, spec)
	}
	return specs
}

// registerCatalogGivens binds the lists of sources that a catalog is built from.
func (w *world) registerCatalogGivens(steps *binder) {
	steps.Given(`^an empty list of sources$`, func() error { return w.giveSources([]contract.Source{}, nil) })
	steps.Given(`^(\d+) valid outline sources with distinct IDs and distinct credentials$`, func(count int) error {
		return w.giveSources(sourcesOf(numberedOutlineSpecs(count)...))
	})
	steps.Given(`^a list of one source that has no ID$`, w.giveSourceWithNoID)
	steps.Given(`^two valid outline sources that both have the ID "([^"]*)"$`, func(id string) error {
		return w.giveSources(sourcesOf(outlineSpec(id), outlineSpec(id)))
	})
	steps.Given(`^one valid jira source with no identity name$`, func() error {
		return w.giveSources(sourcesOf(sourceSpec{
			kind: contract.KindJira, id: "jira", host: "a.example.test", credential: "JIRA_API_KEY", tags: nil,
		}))
	})
	steps.Given(`^one valid outline source that names the identity "([^"]*)"$`, func(identity string) error {
		source, err := outlineSpec("docs").source()
		if err != nil {
			return err
		}
		source, err = withIdentity(source, identity)
		return w.giveSources([]contract.Source{source}, err)
	})
	steps.Given(`^two valid outline sources on the host "([^"]*)" that share the credential "([^"]*)"$`,
		func(host, credential string) error {
			return w.giveSources(sourcesOf(
				sourceSpec{kind: contract.KindOutline, id: "a", host: host, credential: credential, tags: nil},
				sourceSpec{kind: contract.KindOutline, id: "b", host: host, credential: credential, tags: nil},
			))
		})
	steps.Given(`^a valid outline source on "([^"]*)" and a second on "([^"]*)", both with the credential "([^"]*)"$`,
		func(first, second, credential string) error {
			return w.giveSources(sourcesOf(
				sourceSpec{kind: contract.KindOutline, id: "a", host: first, credential: credential, tags: nil},
				sourceSpec{kind: contract.KindOutline, id: "b", host: second, credential: credential, tags: nil},
			))
		})
	steps.Given(`^two valid jira sources with the identity "([^"]*)", on the hosts "([^"]*)" and "([^"]*)"$`,
		w.giveTwoJiraSources)
}

func (w *world) giveSourceWithNoID() error {
	endpoint, err := contract.NewEndpoint("https://" + outlineHost)
	if err != nil {
		return fmt.Errorf("endpoint: %w", err)
	}
	credential, err := contract.NewCredentialRef(outlineKey)
	if err != nil {
		return fmt.Errorf("credential: %w", err)
	}
	source := contract.NewSource(contract.SourceID{}, contract.KindOutline, contract.TagSet{}, endpoint, credential)
	return w.giveSources([]contract.Source{source}, nil)
}

func (w *world) giveTwoJiraSources(identity, first, second string) error {
	sources, err := sourcesOf(
		sourceSpec{kind: contract.KindJira, id: "jira-a", host: first, credential: "JIRA_A_API_KEY", tags: nil},
		sourceSpec{kind: contract.KindJira, id: "jira-b", host: second, credential: "JIRA_B_API_KEY", tags: nil},
	)
	if err != nil {
		return err
	}
	for i, source := range sources {
		if sources[i], err = withIdentity(source, identity); err != nil {
			return err
		}
	}
	return w.giveSources(sources, nil)
}

// registerCatalogSteps binds the building, listing, and searching of a catalog of sources.
func (w *world) registerCatalogSteps(steps *binder) {
	steps.Given(`^a catalog of the outline sources "([^"]*)", "([^"]*)", and "([^"]*)"$`,
		func(first, second, third string) error {
			return w.giveCatalog(outlineSpec(first), outlineSpec(second), outlineSpec(third))
		})
	steps.Given(`^a catalog of the outline sources "([^"]*)" and "([^"]*)"$`,
		func(first, second string) error { return w.giveCatalog(outlineSpec(first), outlineSpec(second)) })
	steps.Given(`^a catalog of the sources "a" \(outline, tags "wiki" and "tests"\), "b" \(outline, tag "wiki"\), `+
		`and "c" \(kiwi, tags "wiki" and "tests"\)$`, func() error {
		return w.giveCatalog(outlineSpec("a", "wiki", "tests"), outlineSpec("b", "wiki"), kiwiSpec("c", "wiki", "tests"))
	})
	steps.When(`^the caller builds the catalog$`, func() error {
		build, err := given[buildCatalog](w, "catalog to build")
		if err != nil {
			return err
		}
		catalog, none, err := build()
		w.returns("catalog", catalog, err, none)
		return nil
	})
	steps.Then(`^the catalog is built and holds (\d+) sources$`, func(count int) error {
		catalog, err := returned[contract.Catalog](w, "catalog")
		if err != nil {
			return err
		}
		return is("sources held", len(catalog.All()), count)
	})
	w.registerSearchSteps(steps)
}

// registerSearchSteps binds the listing of a catalog, and finding its sources by ID and by filter.
func (w *world) registerSearchSteps(steps *binder) {
	steps.When(`^the caller lists the sources of the catalog$`, func() error {
		catalog, err := given[contract.Catalog](w, "catalog")
		if err != nil {
			return err
		}
		ids := idsOf(catalog.All())
		w.returns("sources", ids, nil, len(ids) == 0)
		return nil
	})
	steps.When(`^the caller finds the source with the ID "([^"]*)"$`, w.findByID)
	steps.When(`^the caller finds the sources with the filter "([^"]*)"$`, w.findByFilter)
	steps.Then(`^the sources are listed in the order "([^"]*)", "([^"]*)", "([^"]*)"$`,
		func(first, second, third string) error {
			ids, err := returned[[]string](w, "sources")
			if err != nil {
				return err
			}
			return sameList("listed order", ids, []string{first, second, third})
		})
	steps.Then(`^the result is "(found|not found)"$`, func(want string) error {
		found, err := returned[bool](w, "lookup")
		if err != nil {
			return err
		}
		result := "not found"
		if found {
			result = "found"
		}
		return isText("result", result, want)
	})
	steps.Then(`^the sources found are "([^"]*)"$`, func(want string) error {
		ids, err := returned[[]string](w, "found sources")
		if err != nil {
			return err
		}
		return sameList("found", ids, listOf(want))
	})
}

func (w *world) findByID(raw string) error {
	catalog, err := given[contract.Catalog](w, "catalog")
	if err != nil {
		return err
	}
	id, err := contract.NewSourceID(raw)
	if err != nil {
		return fmt.Errorf("source ID %q: %w", raw, err)
	}
	_, found := catalog.ByID(id)
	w.returns("lookup", found, nil, !found)
	return nil
}

// filterArguments reads the words of a filter, such as "kind kiwi and tags wiki and tests", into the kind and the tags
// that the filter is built from.
func filterArguments(text string) (*string, []string, error) {
	if text == "no kind and no tags" {
		return nil, nil, nil
	}
	words := regexp.MustCompile(`^(?:kind (\w+))?(?: and )?(?:tags? (\w+(?: and \w+)*))?$`).FindStringSubmatch(text)
	if words == nil || text == "" {
		return nil, nil, fmt.Errorf("the scenario names the filter %q, which this binding cannot read", text)
	}
	var (
		kind *string
		tags []string
	)
	if words[1] != "" {
		kind = &words[1]
	}
	if words[2] != "" {
		tags = strings.Split(words[2], " and ")
	}
	return kind, tags, nil
}

func (w *world) findByFilter(text string) error {
	catalog, err := given[contract.Catalog](w, "catalog")
	if err != nil {
		return err
	}
	kind, tags, err := filterArguments(text)
	if err != nil {
		return err
	}
	filter, err := contract.NewSourceFilter(kind, tags...)
	if err != nil {
		return fmt.Errorf("filter %q: %w", text, err)
	}
	ids := idsOf(catalog.Find(filter))
	w.returns("found sources", ids, nil, len(ids) == 0)
	return nil
}

// registerSelectionSteps binds the source filters, the selection of one source, and what a source reports.
func (w *world) registerSelectionSteps(steps *binder) {
	w.registerFilterSteps(steps)
	steps.Given(`^a catalog of the outline source "([^"]*)" and the kiwi source "([^"]*)"$`,
		func(outline, kiwi string) error { return w.giveCatalog(outlineSpec(outline), kiwiSpec(kiwi)) })
	steps.Given(`^a catalog of the outline source "([^"]*)"$`,
		func(id string) error { return w.giveCatalog(outlineSpec(id)) })
	steps.When(`^the caller selects a source of the kind "([^"]*)" with the ID "([^"]*)"$`,
		func(kind, raw string) error {
			id, err := contract.NewSourceID(raw)
			if err != nil {
				return fmt.Errorf("source ID %q: %w", raw, err)
			}
			return w.selectSource(kind, &id)
		})
	steps.When(`^the caller selects a source of the kind "([^"]*)" with no ID$`,
		func(kind string) error { return w.selectSource(kind, nil) })
	steps.Then(`^the source "([^"]*)" is selected$`, func(want string) error {
		source, err := returned[contract.Source](w, "source")
		if err != nil {
			return err
		}
		return isText("selected source", source.ID().String(), want)
	})
	steps.Then(`^the call returns the unknown source error for "([^"]*)" and no source$`, func(sourceID string) error {
		if err := w.refused("source"); err != nil {
			return err
		}
		if !errors.Is(w.err, contract.ErrUnknownSource) {
			return fmt.Errorf("error = %w, want the unknown source error", w.err)
		}
		return hasText(w.err, fmt.Sprintf("unknown source %q", sourceID))
	})
	w.registerSourceReportSteps(steps)
}

// registerFilterSteps binds the filters that are refused.
func (w *world) registerFilterSteps(steps *binder) {
	steps.Given(`^the filter kind "([^"]*)"$`, w.giveText("filter kind"))
	steps.Given(`^no filter kind and the tag "([^"]*)"$`, w.giveText("filter tag"))
	steps.When(`^the caller builds a source filter from the kind and no tags$`, func() error {
		kind, err := given[string](w, "filter kind")
		if err != nil {
			return err
		}
		w.buildFilter(&kind)
		return nil
	})
	// No kind is given: an empty kind text would be refused as an unknown kind before the tag is read.
	steps.When(`^the caller builds a source filter from the tag$`, func() error {
		tag, err := given[string](w, "filter tag")
		if err != nil {
			return err
		}
		w.buildFilter(nil, tag)
		return nil
	})
}

func (w *world) buildFilter(kind *string, tags ...string) {
	filter, err := contract.NewSourceFilter(kind, tags...)
	w.returns("filter", filter, err, filter.Kind == nil && len(filter.Tags.Values()) == 0)
}

func (w *world) selectSource(name string, sourceID *contract.SourceID) error {
	catalog, err := given[contract.Catalog](w, "catalog")
	if err != nil {
		return err
	}
	kind, err := contract.BuiltinKinds().Kind(name)
	if err != nil {
		return fmt.Errorf("kind %q: %w", name, err)
	}
	source, err := catalog.Select(kind, sourceID)
	w.returns("source", source, err, reflect.ValueOf(source).IsZero())
	return nil
}

// registerSourceReportSteps binds what one source reports: its summary and its plugin.
func (w *world) registerSourceReportSteps(steps *binder) {
	steps.Given(`^one valid outline source "([^"]*)" with the tags "([^"]*)" and "([^"]*)"$`,
		func(id, first, second string) error { return w.giveSource(outlineSpec(id, first, second)) })
	steps.Given(`^one valid outline source "([^"]*)" with no plugin$`,
		func(id string) error { return w.giveSource(outlineSpec(id)) })
	steps.Given(`^one valid outline source "([^"]*)" with the plugin path "([^"]*)" and its pin$`, w.givePluggedSource)
	steps.When(`^the caller reads the summary of the source$`, func() error {
		source, err := given[contract.Source](w, "source")
		if err != nil {
			return err
		}
		w.returns("summary", source.Summary(), nil, false)
		return nil
	})
	steps.When(`^the caller reads whether the source has a plugin$`, func() error {
		source, err := given[contract.Source](w, "source")
		if err != nil {
			return err
		}
		w.returns("plugin state", source.HasPlugin(), nil, false)
		return nil
	})
	steps.Then(`^the summary holds the ID "([^"]*)", the kind "([^"]*)", and the tags "([^"]*)" and "([^"]*)" `+
		`and nothing else$`, w.summaryIs)
	steps.Then(`^the source has a plugin and its plugin path is "([^"]*)"$`, w.sourceHasPlugin)
	steps.Then(`^the source has no plugin$`, w.sourceHasNoPlugin)
}

func (w *world) giveSource(spec sourceSpec) error {
	source, err := spec.source()
	if err != nil {
		return err
	}
	w.give("source", source)
	return nil
}

func (w *world) givePluggedSource(id, path string) error {
	ref, err := contract.NewPluginRef(path, validPluginPin)
	if err != nil {
		return fmt.Errorf("plugin reference: %w", err)
	}
	source, err := outlineSpec(id).source()
	if err != nil {
		return err
	}
	w.give("source", source.WithPlugin(ref))
	return nil
}

func (w *world) summaryIs(id, kind, first, second string) error {
	summary, err := returned[contract.SourceSummary](w, "summary")
	if err != nil {
		return err
	}
	want := contract.SourceSummary{ID: id, Kind: kind, Tags: []string{first, second}}
	if !reflect.DeepEqual(summary, want) {
		return fmt.Errorf("summary = %+v, want %+v", summary, want)
	}
	return nil
}

// pluginStateIs checks whether the source reported a plugin, and returns the path of the plugin it holds.
func (w *world) pluginStateIs(want bool) (string, error) {
	has, err := returned[bool](w, "plugin state")
	if err != nil {
		return "", err
	}
	if err = is("HasPlugin", has, want); err != nil {
		return "", err
	}
	source, err := given[contract.Source](w, "source")
	if err != nil {
		return "", err
	}
	return source.Plugin().Path(), nil
}

func (w *world) sourceHasPlugin(want string) error {
	path, err := w.pluginStateIs(true)
	if err != nil {
		return err
	}
	return isText("plugin path", path, want)
}

func (w *world) sourceHasNoPlugin() error {
	path, err := w.pluginStateIs(false)
	if err != nil {
		return err
	}
	if strings.TrimSpace(path) != "" {
		return fmt.Errorf("plugin path = %q, want none", path)
	}
	return nil
}
