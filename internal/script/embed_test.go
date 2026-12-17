package script

import (
	"context"
	"strings"
	"testing"
)

func TestReplyEmbed(t *testing.T) {
	effects, err := Run(context.Background(), Input{Kind: KindLua, Source: `reply({
  content = "hi",
  embed = {
    title = "Rules", description = "Be nice.", color = "#5865F2",
    url = "https://example.com",
    footer = { text = "mods", iconUrl = "https://example.com/i.png" },
    author = "Squirrel", thumbnail = "https://example.com/t.png",
    fields = { { name = "One", value = "1", inline = true }, { name = "Two", value = 2 } },
  },
})`})
	if err != nil {
		t.Fatal(err)
	}
	if len(effects) != 1 || effects[0].Op != OpReply || effects[0].Value != "hi" || len(effects[0].Embeds) != 1 {
		t.Fatalf("%+v", effects)
	}
	e := effects[0].Embeds[0]
	if e.Title != "Rules" || e.Color != 0x5865F2 || e.Footer != "mods" || e.FooterIcon == "" || e.Author != "Squirrel" ||
		len(e.Fields) != 2 || !e.Fields[0].Inline || e.Fields[1].Value != "2" {
		t.Fatalf("%+v", e)
	}
}

func TestEmbedShorthandAndReturn(t *testing.T) {
	effects, err := Run(context.Background(), Input{Kind: KindLua, Source: `return { title = "Hey", color = 0xFF0000, timestamp = true }`})
	if err != nil {
		t.Fatal(err)
	}
	if len(effects) != 1 || effects[0].Value != "" || len(effects[0].Embeds) != 1 ||
		effects[0].Embeds[0].Color != 0xFF0000 || effects[0].Embeds[0].Timestamp == "" {
		t.Fatalf("%+v", effects)
	}
	effects, err = Run(context.Background(), Input{Kind: KindLua, AuthorID: "1", Source: `dm({ description = "psst" })`})
	if err != nil {
		t.Fatal(err)
	}
	if len(effects) != 1 || effects[0].Op != OpDM || effects[0].Embeds[0].Description != "psst" {
		t.Fatalf("%+v", effects)
	}
}

func TestEmbedLimits(t *testing.T) {
	cases := map[string]string{
		`reply({ colour = "red" })`:                                        "unknown key",
		`reply({ title = string.rep("a", 257) })`:                          "256",
		`reply({ url = "javascript:alert(1)", title = "x" })`:              "http",
		`reply({ color = "#12345", title = "x" })`:                         "hex color",
		`reply({ color = 0x1000000, title = "x" })`:                        "hex color",
		`reply({ fields = { { name = "a" } } })`:                           "name and a value",
		`reply({ content = "  " })`:                                        "empty",
		`reply({ footer = "x", color = 1, image = 3 })`:                    "link",
		`reply({ embeds = {} })`:                                           "empty",
		`reply({ embed = { title = "a" }, embeds = { { title = "b" } } })`: "not both",
		`reply({ embeds = { {title="a"},{title="a"},{title="a"},{title="a"},{title="a"},{title="a"},{title="a"},{title="a"},{title="a"},{title="a"},{title="a"} } })`: "10 embeds",
		`local e = {} for i = 1, 2 do e[i] = { description = string.rep("a", 4000) } end reply({ embeds = e })`:                                                       "6000",
		`reply({})`:   "needs a title",
		`reply(true)`: "text or a table",
	}
	for source, want := range cases {
		_, err := Run(context.Background(), Input{Kind: KindLua, Source: source})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", source, err, want)
		}
	}
}
