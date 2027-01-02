package unit_test

import (
	"fmt"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// numberedTags returns the tags t01 to the tag of number count.
func numberedTags(count int) []string {
	tags := make([]string, 0, count)
	for i := 1; i <= count; i++ {
		tags = append(tags, fmt.Sprintf("t%02d", i))
	}
	return tags
}

// buildTagSet keeps the tag set that the raw tags build.
func (w *world) buildTagSet(raw []string) {
	set, err := contract.NewTagSet(raw...)
	w.returns("tag set", set, err, len(set.Values()) == 0)
}

// registerTagSteps binds the sentences of the tags and the tag sets. The feature file is identifiers.feature.
func (w *world) registerTagSteps(steps *binder) {
	steps.Given(`^a tag made of (\d+) letter a characters$`, w.giveLetters("text"))
	steps.Given(`^the tags "([^"]*)", "([^"]*)", and "([^"]*)" in that order$`,
		func(first, second, third string) { w.give("tags", []string{first, second, third}) })
	steps.Given(`^sixteen distinct tags named t01 to t16$`, func() { w.give("tags", numberedTags(16)) })
	steps.Given(`^seventeen distinct tags named t01 to t17$`, func() { w.give("tags", numberedTags(17)) })
	steps.Given(`^a tag set holding the tags "([^"]*)" and "([^"]*)"$`, func(first, second string) error {
		set, err := contract.NewTagSet(first, second)
		if err != nil {
			return fmt.Errorf("tag set: %w", err)
		}
		w.give("tag set", set)
		return nil
	})
	steps.When(`^the caller builds a tag from the text$`, w.withText(func(text string) {
		tag, err := contract.NewTag(text)
		w.returns("tag", tag, err, tag == (contract.Tag{}))
	}))
	steps.When(`^the caller builds a tag set from them$`, func() error {
		raw, err := given[[]string](w, "tags")
		if err != nil {
			return err
		}
		w.buildTagSet(raw)
		return nil
	})
	steps.When(`^the caller asks whether the set contains the tags "([^"]*)"$`,
		func(wanted string) error { return w.contains(listOf(wanted)) })
	steps.When(`^the caller asks whether the set contains an empty tag set$`,
		func() error { return w.contains(nil) })
	w.registerTagOutcomes(steps)
}

// registerTagOutcomes binds the sentences about a built or refused tag and tag set.
func (w *world) registerTagOutcomes(steps *binder) {
	steps.Then(`^the tag is built and its text is "([^"]*)"$`, w.tagTextIs)
	steps.Then(`^the tag is built and its text is the (\d+) letter a characters$`, func(count int) error {
		text, err := given[string](w, "text")
		if err != nil {
			return err
		}
		if err := is("characters given", len(text), count); err != nil {
			return err
		}
		return w.tagTextIs(text)
	})
	steps.Then(`^the call returns the invalid tag error and no tag$`, func() error {
		if err := w.refused("tag"); err != nil {
			return err
		}
		return matches(w.err, contract.ErrInvalidTag)
	})
	steps.Then(`^the tag set is built and its values are "([^"]*)" and "([^"]*)"$`, func(first, second string) error {
		set, err := returned[contract.TagSet](w, "tag set")
		if err != nil {
			return err
		}
		return sameList("tag set values", set.Values(), []string{first, second})
	})
	steps.Then(`^the tag set is built and holds sixteen tags$`, func() error {
		set, err := returned[contract.TagSet](w, "tag set")
		if err != nil {
			return err
		}
		return is("tags held", len(set.Values()), 16)
	})
	// A set of too many tags has its own error, which reads as the invalid tag error does.
	steps.Then(`^the call returns the invalid tag error and no tag set$`, func() error {
		if err := w.refused("tag set"); err != nil {
			return err
		}
		return matches(w.err, contract.ErrTooManyTags)
	})
}

// tagTextIs checks the text of the built tag. A tag has no text accessor of its own, so its text is read through the
// set that holds it.
func (w *world) tagTextIs(want string) error {
	if _, err := returned[contract.Tag](w, "tag"); err != nil {
		return err
	}
	text, err := given[string](w, "text")
	if err != nil {
		return err
	}
	set, err := contract.NewTagSet(text)
	if err != nil {
		return fmt.Errorf("tag set: %w", err)
	}
	return sameList("tag text", set.Values(), []string{want})
}

func (w *world) contains(wanted []string) error {
	set, err := given[contract.TagSet](w, "tag set")
	if err != nil {
		return err
	}
	other, err := contract.NewTagSet(wanted...)
	if err != nil {
		return fmt.Errorf("tag set: %w", err)
	}
	w.returns("answer", set.ContainsAll(other), nil, false)
	return nil
}
