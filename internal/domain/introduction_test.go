package domain

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIntroductionFixture(t *testing.T) {
	source := introductionFixture(t)
	blanks, err := IntroductionBlanks(source)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"name", "age", "gender", "pronouns", "sexuality", "location", "interests", "about"}
	if questionNames(blanks) != strings.Join(want, ",") {
		t.Fatalf("blanks %v", blanks)
	}
	for _, blank := range blanks {
		multi := blank.Name == "interests" || blank.Name == "about"
		if blank.Multiline != multi {
			t.Fatalf("%s multiline %v", blank.Name, blank.Multiline)
		}
		if IntroductionPrompt(blank) == "" || (blank.Name == "interests" && blank.Label != "Hobbies/Interests") || (blank.Name == "about" && blank.Label != "About Me") || (blank.Name == "name" && blank.Label != "Name") {
			t.Fatalf("prompt %#v", blank)
		}
	}
	pages := IntroductionPages(blanks)
	if len(pages) != 2 || len(pages[0]) != 5 || len(pages[1]) != 3 {
		t.Fatalf("pages %#v", pages)
	}
	if IntroductionLabel("interests") != "Interests" || IntroductionLabel("about_me") != "About Me" {
		t.Fatalf("labels %q %q", IntroductionLabel("interests"), IntroductionLabel("about_me"))
	}
	answers := map[string]string{
		"username": "not-a-question", "name": "Fern", "age": "30", "gender": "woman",
		"pronouns": "she/her", "sexuality": "queer", "location": "the canopy",
		"interests": "moss", "about": "I watch the trail.",
	}
	bio, err := RenderIntroduction(source, "fern_user", answers)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(bio, "New User Intro: fern_user") || strings.Contains(bio, "not-a-question") || !strings.Contains(bio, "**Name:** Fern") || !strings.Contains(bio, "**About Me:** I watch the trail.") {
		t.Fatalf("bio %s", bio)
	}
	onlyName, err := IntroductionBlanks("Hello {{username}}")
	if err != nil || len(onlyName) != 0 {
		t.Fatalf("username-only blanks %v %v", onlyName, err)
	}
	bio, err = RenderIntroduction("Hello {{ username }}", "fern_user", map[string]string{"username": "other"})
	if err != nil || bio != "Hello fern_user" {
		t.Fatalf("derived username %q %v", bio, err)
	}
	mention := "<@111111111111111111>"
	bio, err = RenderIntroduction("Hello {{ username }}", mention, nil)
	if err != nil || bio != "Hello "+mention {
		t.Fatalf("mention %q %v", bio, err)
	}
	spaced, err := IntroductionBlanks("{{ name }} {{ interests | multiline }}")
	if err != nil || len(spaced) != 2 || spaced[0].Name != "name" || spaced[0].Multiline || spaced[1].Name != "interests" || !spaced[1].Multiline {
		t.Fatalf("spaced blanks %v %v", spaced, err)
	}
}

func TestIntroductionTemplateRules(t *testing.T) {
	if _, err := IntroductionBlanks("  "); err == nil {
		t.Fatal("expected an empty template to fail")
	}
	if _, err := IntroductionBlanks("Hello there."); err == nil {
		t.Fatal("expected a template with no blanks to fail")
	}
	if _, err := IntroductionBlanks("{% for item in items %}{{ item }}{% endfor %}"); err == nil {
		t.Fatal("expected a loop to fail")
	}
	if _, err := IntroductionBlanks(`{% include "secret.liquid" %}`); err == nil {
		t.Fatal("expected include to fail")
	}
	name, err := IntroductionChannelName("  ")
	if err != nil || name != "introductions" {
		t.Fatalf("empty name %q %v", name, err)
	}
	name, err = IntroductionChannelName("Introductions")
	if err != nil || name != "introductions" {
		t.Fatalf("typed name %q %v", name, err)
	}
	if _, err := IntroductionChannelName("!!"); err == nil {
		t.Fatal("expected a bad channel name to fail")
	}
	if _, err := RenderIntroduction("{{about}}", "", map[string]string{"about": "   "}); err == nil {
		t.Fatal("expected a blank answer to fail")
	}
	long := strings.Repeat("a", MaxIntroductionBio+1)
	if _, err := RenderIntroduction("{{about}}", "", map[string]string{"about": long}); err == nil {
		t.Fatal("expected a long bio to fail")
	}
	if _, err := RenderIntroduction("Hello {{username}}", "", nil); err == nil {
		t.Fatal("expected a missing username to fail")
	}
	if _, err := RenderIntroduction("{{name}}", "", map[string]string{"name": "Fern\nextra"}); err == nil {
		t.Fatal("expected a line break in a one-line answer to fail")
	}
	bio, err := RenderIntroduction("{{about | multiline | upcase}}", "", map[string]string{"about": "trail"})
	if err != nil || bio != "TRAIL" {
		t.Fatalf("multiline filter %q %v", bio, err)
	}
	mixed, err := IntroductionBlanks("{{ about }} {{ \"About Me\" | ask: \"about\" | multiline }}")
	if err != nil || len(mixed) != 1 || !mixed[0].Multiline || mixed[0].Label != "About Me" {
		t.Fatalf("later multiline %v %v", mixed, err)
	}
	asked, err := RenderIntroduction("**{{ \"Name\" | ask: \"name\" }}:** {{ name }}", "", map[string]string{"name": "Fern"})
	if err != nil || asked != "**Name:** Fern" {
		t.Fatalf("ask %q %v", asked, err)
	}
	action, extra, ok := ParseIntroID(IntroCustomID("continue", "abc"))
	if !ok || action != "continue" || extra != "abc" {
		t.Fatalf("continue id %q %q %v", action, extra, ok)
	}
}

func questionNames(blanks []IntroductionQuestion) string {
	names := make([]string, len(blanks))
	for i, blank := range blanks {
		names[i] = blank.Name
	}
	return strings.Join(names, ",")
}

func introductionFixture(t *testing.T) string {
	t.Helper()
	path := "server-intro-example.md"
	for range 6 {
		body, err := os.ReadFile(path)
		if err == nil {
			return string(body)
		}
		path = filepath.Join("..", path)
	}
	t.Fatal("missing server-intro-example.md")
	return ""
}
