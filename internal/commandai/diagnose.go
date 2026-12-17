package commandai

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/script"
)

// MaxTestArgsRunes caps the sample arguments an admin may type for a test run.
const MaxTestArgsRunes = 300

// TestInput is what a test run pretends the member typed and who they are.
type TestInput struct {
	Prefix    string
	GuildID   string
	GuildName string
	// Args is the text after the command name, as a member would type it.
	Args string
	// Roles are the roles selected for the command, so addRole and removeRole can resolve them.
	Roles []script.Role
}

// RunResult is what happened when the script ran once in the real sandbox.
type RunResult struct {
	OK      bool     `json:"ok"`
	Error   string   `json:"error,omitempty"`
	Effects []string `json:"effects"`
}

// Diagnosis is the checker's report and one test run, for troubleshooting a script.
type Diagnosis struct {
	Check Check     `json:"check"`
	Run   RunResult `json:"run"`
	Args  string    `json:"args"`
}

var mentionToken = regexp.MustCompile(`^<@!?(\d{5,25})>$`)

// Test author and mention ids. They are not real users; effects never leave the sandbox.
const (
	testAuthorID  = "100000000000000001"
	testMentionID = "100000000000000002"
)

// Diagnose checks a script and runs it once with sample input. Nothing it asks for is applied.
func Diagnose(ctx context.Context, source string, in TestInput) Diagnosis {
	d := Diagnosis{Check: CheckScript(source), Args: in.Args, Run: RunResult{Effects: []string{}}}
	if strings.TrimSpace(source) == "" {
		d.Run.Error = "There is no script to run."
		return d
	}
	args := strings.Fields(in.Args)
	mentions := []script.Member{}
	for _, word := range args {
		if m := mentionToken.FindStringSubmatch(word); m != nil {
			mentions = append(mentions, script.Member{ID: m[1], Name: "mentioned", Display: "Mentioned Member"})
		}
	}
	if len(mentions) == 0 && strings.Contains(source, "mentions") {
		// Scripts that read mentions usually need one to get past their usage hint.
		mentions = append(mentions, script.Member{ID: testMentionID, Name: "sam", Display: "Sam"})
	}
	prefix := in.Prefix
	if prefix == "" {
		prefix = "!"
	}
	effects, err := script.Run(ctx, script.Input{
		Kind:          script.KindLua,
		Source:        source,
		Prefix:        prefix,
		Args:          args,
		ArgsText:      strings.Join(args, " "),
		AuthorID:      testAuthorID,
		AuthorName:    "ada",
		AuthorDisplay: "Ada",
		AuthorRoleIDs: []string{},
		ChannelID:     "100000000000000003",
		GuildID:       in.GuildID,
		GuildName:     in.GuildName,
		Allowed:       in.Roles,
		Mentions:      mentions,
	})
	if err != nil {
		d.Run.Error = runError(err)
		return d
	}
	d.Run.OK = true
	names := map[string]string{}
	for _, role := range in.Roles {
		names[role.ID] = role.Name
	}
	for _, e := range effects {
		d.Run.Effects = append(d.Run.Effects, describeEffect(e, names))
	}
	if len(d.Run.Effects) == 0 {
		d.Run.Effects = append(d.Run.Effects, "Did nothing: no reply, DM, timer, reaction, or role change.")
	}
	return d
}

func describeEffect(e script.Effect, roleNames map[string]string) string {
	switch e.Op {
	case script.OpReply, script.OpDM:
		what := "Replied"
		if e.Op == script.OpDM {
			what = "Sent a DM to the author"
			if e.Target != "" {
				what = "Sent a DM to a mentioned member"
			}
		}
		parts := []string{}
		if strings.TrimSpace(e.Value) != "" {
			parts = append(parts, quoteShort(e.Value))
		}
		for _, embed := range e.Embeds {
			title := embed.Title
			if title == "" {
				title = embed.Description
			}
			parts = append(parts, "an embed "+quoteShort(title))
		}
		return what + ": " + strings.Join(parts, " with ")
	case script.OpTimer:
		wait := domain.FormatDuration(time.Duration(e.Seconds) * time.Second)
		what := "Started a timer that DMs the author once in " + wait
		if e.Repeat {
			what = "Started a timer that DMs the author every " + wait
		}
		parts := []string{}
		if strings.TrimSpace(e.Value) != "" {
			parts = append(parts, quoteShort(e.Value))
		}
		for _, embed := range e.Embeds {
			title := embed.Title
			if title == "" {
				title = embed.Description
			}
			parts = append(parts, "an embed "+quoteShort(title))
		}
		return what + ": " + strings.Join(parts, " with ")
	case script.OpStopTimers:
		return "Stopped the author's timers for this command"
	case script.OpReact:
		return "Reacted with " + e.Value
	case script.OpDelete:
		return "Deleted the command message"
	case script.OpAddRole, script.OpRemoveRole:
		verb := "Added the role"
		if e.Op == script.OpRemoveRole {
			verb = "Removed the role"
		}
		name := roleNames[e.Value]
		if name == "" {
			name = e.Value
		}
		return verb + " " + quoteShort(name)
	default:
		return e.Op
	}
}

// promptText renders a diagnosis for the system prompt.
func (d Diagnosis) promptText() string {
	var b strings.Builder
	if d.Check.OK {
		b.WriteString("- Checker: no problems found.\n")
	} else {
		b.WriteString("- Checker found:\n")
		for _, p := range d.Check.Problems {
			fmt.Fprintf(&b, "  - %s\n", p)
		}
	}
	args := d.Args
	if strings.TrimSpace(args) == "" {
		args = "(no arguments)"
	}
	fmt.Fprintf(&b, "- Test run in the real sandbox, as member \"Ada\" typing the command with: %s\n", args)
	if d.Run.OK {
		for _, e := range d.Run.Effects {
			fmt.Fprintf(&b, "  - %s\n", e)
		}
	} else {
		fmt.Fprintf(&b, "  - It failed with this error: %s\n", d.Run.Error)
	}
	return b.String()
}

// runError drops the Lua stack trace, which only says "main chunk" for a command.
func runError(err error) string {
	text := err.Error()
	if i := strings.Index(text, "stack traceback"); i >= 0 {
		text = text[:i]
	}
	text = strings.TrimPrefix(strings.TrimSpace(text), "<string>:")
	return script.ErrorText(fmt.Errorf("line %s", text))
}
