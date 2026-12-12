package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/alexleyn/csm/core/session"
)

var sortCols = map[string]session.Column{
	"id": session.ColID, "name": session.ColName, "path": session.ColPath, "model": session.ColModel,
	"created": session.ColCreated, "modified": session.ColModified, "git": session.ColGit,
	"size": session.ColSize, "messages": session.ColMessages,
}

func (a *app) listCmd() *cobra.Command {
	var sortKey, filter string
	var asc, desc, asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List sessions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			col, ok := sortCols[sortKey]
			if !ok {
				return fmt.Errorf("unknown --sort column %q", sortKey)
			}
			if asc && desc {
				return fmt.Errorf("--asc and --desc are mutually exclusive")
			}
			if filter != "" && filter != "missing" && filter != "running" {
				return fmt.Errorf("unknown --filter %q (use missing or running)", filter)
			}
			ss, err := a.scan()
			if err != nil {
				return err
			}
			var rows []session.Session
			for _, s := range ss {
				if (filter == "missing" && !s.RootMissing) || (filter == "running" && !s.Running) {
					continue
				}
				rows = append(rows, s)
			}
			// modified (the default) is newest first; other columns ascending unless --desc.
			session.SortBy(rows, col, desc || (!asc && !cmd.Flags().Changed("sort")))
			if asJSON {
				if rows == nil {
					rows = []session.Session{}
				}
				b, err := json.MarshalIndent(rows, "", "  ")
				if err != nil {
					return err
				}
				fmt.Fprintln(a.out, string(b))
				return nil
			}
			tw := tabwriter.NewWriter(a.out, 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "UID\tNAME\tPATH\tMODEL\tCREATED\tMODIFIED\tGIT\tSIZE\tMSGS")
			for _, s := range rows {
				name := s.Name
				if name == "" && s.Meta.FirstPrompt != "" {
					name = `"` + oneLine(s.Meta.FirstPrompt, 40) + `"`
				}
				if s.Running {
					name += " ●"
				}
				path := tildePath(s.Root)
				if s.RootMissing {
					path = "⚠ " + path
				}
				git := "-"
				if s.HasGit {
					git = "yes"
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d\n", short(s.ID), strings.TrimSpace(name), path,
					s.Meta.LastModel, fmtTime(s.Meta.Created), fmtTime(s.Meta.Modified), git, humanSize(s.Size), s.Meta.Messages)
			}
			return tw.Flush()
		},
	}
	f := cmd.Flags()
	f.StringVar(&sortKey, "sort", "modified", "sort column: id|name|path|model|created|modified|git|size|messages")
	f.BoolVar(&asc, "asc", false, "ascending order")
	f.BoolVar(&desc, "desc", false, "descending order")
	f.StringVar(&filter, "filter", "", "show only: missing (folder gone) | running")
	f.BoolVar(&asJSON, "json", false, "output full session objects as JSON")
	return cmd
}
