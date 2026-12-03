package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/PillowPillow/den/v2/internal/config"
	"github.com/PillowPillow/den/v2/internal/instance"
	"github.com/PillowPillow/den/v2/internal/nest"
)

func newTaskCmd(deps Deps, denHome *string) *cobra.Command {
	var (
		o instance.Options
		t instance.TaskOptions
	)
	cmd := &cobra.Command{
		Use:               "task <nest> [-w <branch>] [--only a,b | --without a,b] [--repo <path>]... [--workdir <vm path>] [--json] -- \"<prompt>\"",
		Short:             "Create a nest's instance if needed, run Claude on one prompt without a terminal, and return its exit code",
		Args:              cobra.ArbitraryArgs,
		ValidArgsFunction: completeNest(deps, denHome),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Here, before any other check, with the remedy Prepare's own refusal lacks.
			if o.Selection.Interactive {
				return errors.New("-i cannot be used with den task: it never asks — use --only/--without to pick the optional repos")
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
				return fmt.Errorf("den task needs a nest; %s — run `den task <nest> [options] -- \"<prompt>\"`", seen)
			}
			if !dashed {
				return errors.New("den task needs `--` and a prompt — run `den task <nest> [options] -- \"<prompt>\"`")
			}
			if len(names) > 1 {
				return fmt.Errorf("den task takes one nest before `--`, got %d arguments — run `den task <nest> [options] -- \"<prompt>\"`", len(names))
			}
			o.Nest = names[0]
			if len(after) == 0 || (len(after) == 1 && strings.TrimSpace(after[0]) == "") {
				return errors.New("the prompt after `--` is empty — den task needs one: `den task <nest> [options] -- \"<prompt>\"`")
			}
			if t.Prompt, err = checkPrompt("task", o.Nest, after); err != nil {
				return err
			}
			if t.SessionID, err = deps.NewSessionID(); err != nil {
				return err
			}
			// Out is stderr: only claude's own output may reach a piped stdout.
			d := instance.Deps{
				Sbx: deps.Sbx, Git: deps.Git, Prompt: deps.Prompt, DenHome: home, Cwd: cwd,
				Out: cmd.ErrOrStderr(), Err: cmd.ErrOrStderr(),
			}
			return explainNoTemplate(cmd.Context(), deps, instance.Task(cmd.Context(), d, o, t))
		},
	}
	f := cmd.Flags()
	f.StringVarP(&o.Branch, "worktree", "w", "", "run on a git worktree of every repo, on this branch")
	f.StringSliceVar(&o.Selection.Only, "only", nil, "keep only these optional repos")
	f.StringSliceVar(&o.Selection.Without, "without", nil, "drop these optional repos")
	f.StringArrayVar(&o.Selection.Repos, "repo", nil, "also mount this folder, kept with the instance (repeatable)")
	f.BoolVarP(&o.Selection.Interactive, "interactive", "i", false, "refused: den task never asks")
	f.StringVar(&o.Workdir, "workdir", "", "folder Claude starts in, as a VM path")
	_ = cmd.RegisterFlagCompletionFunc("workdir", cobra.NoFileCompletions)
	f.BoolVar(&t.JSON, "json", false, "ask Claude for its result as JSON (--output-format json)")
	return cmd
}
