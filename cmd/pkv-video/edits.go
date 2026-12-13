package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/project"
	"pkv-ai-studio/internal/store"
)

// addOperations derives a command from each registered editing operation, so the
// command line always matches scripts and MCP.
func (a *app) addOperations(groups map[string]*cobra.Command) {
	for _, d := range edit.Definitions() {
		groupName, verb, _ := strings.Cut(d.Name, ".")
		if d.Name == "captions.import" {
			continue // reads a file instead
		}
		if groups[groupName] == nil {
			groups[groupName] = group(groupName, "Edit "+groupName+"s")
		}
		groups[groupName].AddCommand(a.operation(d, verb))
	}
}

func (a *app) operation(d edit.Definition, verb string) *cobra.Command {
	c := &cobra.Command{Use: verb + " <project>", Short: d.Description, Args: cobra.ExactArgs(1)}
	var dryRun bool
	var base int64
	c.Flags().BoolVar(&dryRun, "dry-run", false, "check the edit without saving it")
	c.Flags().Int64Var(&base, "base-revision", 0, "fail unless the project is at this revision")
	values := map[string]*flagValue{}
	for i := range d.Params.NumField() {
		f := d.Params.Field(i)
		name, options, _ := strings.Cut(f.Tag.Get("json"), ",")
		t := f.Type
		if t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		v := &flagValue{typ: t}
		values[name] = v
		added := c.Flags().VarPF(v, kebab(name), "", f.Tag.Get("jsonschema"))
		if t.Kind() == reflect.Bool {
			added.NoOptDefVal = "true"
		}
		if !strings.Contains(options, "omitempty") {
			_ = c.MarkFlagRequired(kebab(name))
		}
	}
	c.RunE = func(c *cobra.Command, args []string) error {
		params := map[string]any{}
		for name, v := range values {
			if v.value != nil {
				params[name] = v.value
			}
		}
		// Shell users expect paths relative to the current directory.
		if path, ok := params["path"].(string); ok {
			abs, err := filepath.Abs(path)
			if err != nil {
				return err
			}
			params["path"] = abs
		}
		raw, err := json.Marshal(params)
		if err != nil {
			return err
		}
		req := store.Request{DryRun: dryRun, Operations: []edit.Operation{{Op: d.Name, Params: raw}}}
		if c.Flags().Changed("base-revision") {
			req.BaseRevision = &base
		}
		return a.edit(c, args[0], req)
	}
	return c
}

func (a *app) edit(c *cobra.Command, path string, req store.Request) error {
	out, err := store.Edit(c.Context(), path, edit.Env{}, req)
	if err != nil {
		return err
	}
	return a.print(c, out, func(w io.Writer) {
		for _, r := range out.Results {
			line, _ := json.Marshal(r.Value)
			fmt.Fprintf(w, "%s %s\n", r.Op, line)
		}
		if out.DryRun {
			fmt.Fprintf(w, "Valid; nothing saved (revision %d)\n", out.Revision)
		} else {
			fmt.Fprintf(w, "Saved revision %d\n", out.Revision)
		}
	})
}

func (a *app) script(name string, dryRun bool) *cobra.Command {
	short := "Apply a JSON editing script as one transaction"
	if dryRun {
		short = "Check a JSON editing script without saving"
	}
	return &cobra.Command{Use: name + " <project> <script|->", Short: short, Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			in := c.InOrStdin()
			if args[1] != "-" {
				f, err := os.Open(args[1])
				if err != nil {
					return err
				}
				defer f.Close()
				in = f
			}
			data, err := io.ReadAll(io.LimitReader(in, 64<<20))
			if err != nil {
				return err
			}
			dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
			dec.DisallowUnknownFields()
			var req store.Request
			if err := dec.Decode(&req); err != nil {
				return &edit.Error{Code: edit.CodeInvalid, Message: "invalid script: " + err.Error()}
			}
			if err := dec.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
				return &edit.Error{Code: edit.CodeInvalid, Message: "invalid script: expected one JSON document"}
			}
			req.DryRun = req.DryRun || dryRun
			return a.edit(c, args[0], req)
		}}
}

func (a *app) scriptOperations() *cobra.Command {
	return &cobra.Command{Use: "operations", Short: "List every operation with its parameter schema", Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			type item struct {
				Op          string `json:"op"`
				Description string `json:"description"`
				Params      any    `json:"params"`
			}
			var items []item
			for _, d := range edit.Definitions() {
				schema, err := d.Schema()
				if err != nil {
					return err
				}
				items = append(items, item{d.Name, d.Description, schema})
			}
			return a.print(c, items, func(w io.Writer) {
				for _, i := range items {
					fmt.Fprintf(w, "%-16s %s\n", i.Op, i.Description)
				}
			})
		}}
}

// flagValue parses a flag into the JSON value its parameter field expects.
type flagValue struct {
	typ   reflect.Type
	value any
}

func (v *flagValue) String() string { return "" }

func (v *flagValue) Type() string {
	switch {
	case v.typ == reflect.TypeFor[project.Rational]():
		return "ratio"
	case v.typ.Kind() == reflect.String:
		return "string"
	case v.typ.Kind() == reflect.Bool:
		return "bool"
	case v.typ.Kind() == reflect.Float64:
		return "number"
	case v.typ.Kind() == reflect.Map, v.typ.Kind() == reflect.Slice, v.typ.Kind() == reflect.Struct:
		return "json"
	}
	return "int"
}

func (v *flagValue) Set(s string) (err error) {
	switch v.Type() {
	case "ratio":
		v.value, err = project.ParseRational(s)
	case "string":
		v.value = s
	case "number":
		v.value, err = strconv.ParseFloat(s, 64)
	case "json":
		if !json.Valid([]byte(s)) {
			return errors.New("not valid JSON")
		}
		v.value = json.RawMessage(s)
	case "bool":
		v.value, err = strconv.ParseBool(s)
	default:
		v.value, err = strconv.ParseInt(s, 10, 64)
	}
	return err
}

// kebab turns sourceStartUs into source-start-us.
func kebab(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsUpper(r) {
			b.WriteByte('-')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
