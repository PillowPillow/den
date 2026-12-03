package cli

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/PillowPillow/den/v2/internal/config"
	"github.com/PillowPillow/den/v2/internal/instance"
	"github.com/PillowPillow/den/v2/internal/nest"
)

// bareWord matches any name a claude subcommand can have, in any case, a superset of the real ones. A
// list of them would go stale: it changes with the Claude Code version each image ships, hidden
// commands included.
var bareWord = regexp.MustCompile(`^[A-Za-z][A-Za-z-]*$`)

// checkPrompt returns the one prompt after `--`, which each caller has already refused when empty:
// that refusal's remedy differs between den up and den task.
func checkPrompt(command, nest string, after []string) (string, error) {
	// One argument, refused otherwise: den joins nothing, so the prompt reaches Claude as
	// typed, and no flag of claude's gets in, which could undo the kit's own.
	if len(after) > 1 {
		return "", fmt.Errorf("den %s takes one prompt after `--`, got %d arguments — put den's options before `--` and quote the prompt: `den %s %s [options] -- \"<prompt>\"`", command, len(after), command, nest)
	}
	// Even after `--`, claude runs a prompt that is a subcommand's name (`update`, `mcp`), and exits
	// on one close to it (`Mcp`). Refused, not padded with a space: den alters no prompt.
	if bareWord.MatchString(after[0]) {
		return "", fmt.Errorf("claude can read the one-word prompt %q as one of its own commands — write more than one word", after[0])
	}
	return after[0], nil
}

func newUpCmd(deps Deps, denHome *string) *cobra.Command {
	var (
		o      instance.Options
		detach bool
	)
	cmd := &cobra.Command{
		Use:   "up <nest> [-w <branch>] [--only a,b | --without a,b | -i] [--repo <path>]... [--workdir <vm path>] [--detach] [-- <prompt>]",
		Short: "Create a nest's instance if needed, then run Claude in it",
		// ArbitraryArgs: a missing nest gets the list of nests, and a misplaced prompt gets the line to
		// run, not cobra's usage line.
		Args:              cobra.ArbitraryArgs,
		ValidArgsFunction: completeNest(deps, denHome),
		RunE: func(cmd *cobra.Command, args []string) error {
			if o.Selection.Interactive && !deps.IsTTY() {
				return errors.New("-i needs a terminal; use --only/--without to pick the optional repos")
			}
			home, err := config.Home(*denHome)
			if err != nil {
				return err
			}
			cwd, err := deps.Getwd()
			if err != nil {
				return fmt.Errorf("reading the current directory: %w", err)
			}
			names, after, dashed := args, []string(nil), false
			if dash := cmd.ArgsLenAtDash(); dash >= 0 {
				names, after, dashed = args[:dash], args[dash:], true
			}
			if len(names) == 0 {
				seen, err := nest.Visible(home, cwd)
				if err != nil {
					return err
				}
				remedy := "den up <nest>"
				if dashed {
					remedy = "den up <nest> [options] -- \"<prompt>\""
				}
				return fmt.Errorf("den up needs a nest; %s — run `%s`", seen, remedy)
			}
			// The remedies below say [options]: run as printed without the -w typed here, they would give the
			// prompt to the instance of the main checkout.
			if len(names) > 1 && dashed {
				return fmt.Errorf("den up takes one nest before `--`, got %d arguments — run `den up <nest> [options] -- \"<prompt>\"`", len(names))
			}
			if len(names) > 1 {
				return fmt.Errorf("den up takes one nest, got %d arguments — to give Claude a first prompt, run `den up %s [options] -- \"<prompt>\"`", len(names), names[0])
			}
			o.Nest = names[0]
			if dashed {
				// --detach starts the VM and no Claude: the prompt would be lost without a word. First, since
				// no rewording of the prompt would pass.
				if detach {
					return errors.New("--detach starts no Claude session to give the prompt to: drop --detach or the prompt")
				}
				if len(after) == 0 || (len(after) == 1 && strings.TrimSpace(after[0]) == "") {
					return errors.New("the prompt after `--` is empty — drop `--` and what follows it to start Claude without one")
				}
				if o.Prompt, err = checkPrompt("up", o.Nest, after); err != nil {
					return err
				}
			}
			d := instance.Deps{
				Sbx: deps.Sbx, Git: deps.Git, Prompt: deps.Prompt, DenHome: home, Cwd: cwd,
				Out: cmd.OutOrStdout(), Err: cmd.ErrOrStderr(), Agent: deps.Agent, IsTTY: deps.IsTTY,
			}
			return explainNoTemplate(cmd.Context(), deps, instance.Up(cmd.Context(), d, o, detach))
		},
	}
	f := cmd.Flags()
	f.StringVarP(&o.Branch, "worktree", "w", "", "run on a git worktree of every repo, on this branch")
	f.StringSliceVar(&o.Selection.Only, "only", nil, "keep only these optional repos")
	f.StringSliceVar(&o.Selection.Without, "without", nil, "drop these optional repos")
	f.StringArrayVar(&o.Selection.Repos, "repo", nil, "also mount this folder, kept with the instance (repeatable)")
	f.BoolVarP(&o.Selection.Interactive, "interactive", "i", false, "pick the optional repos from a checklist")
	f.StringVar(&o.Workdir, "workdir", "", "folder Claude starts in, as a VM path")
	_ = cmd.RegisterFlagCompletionFunc("workdir", cobra.NoFileCompletions)
	f.BoolVar(&detach, "detach", false, "create or start the instance, leave it running, and do not attach")
	return cmd
}
