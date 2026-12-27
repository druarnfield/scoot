// PROTOTYPE (#347), throwaway. What an author writes to read a sheet table.
package main

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

type pipeline struct {
	Name     string    `yaml:"-"`
	Text     string    `yaml:"-"`
	Source   string    `yaml:"source"`
	Files    string    `yaml:"files"`
	Excel    excel     `yaml:"excel"`
	Columns  columns   `yaml:"columns"`
	Target   string    `yaml:"target"`
	Strategy string    `yaml:"strategy"`
	GroupBy  []string  `yaml:"group_by"`
	Key      []string  `yaml:"key"`
	Rest     yaml.Node `yaml:"-"`
}

type excel struct {
	Sheet       oneOrMany   `yaml:"sheet"`         // one sheet must match
	Sheets      oneOrMany   `yaml:"sheets"`        // every sheet that matches
	ExcelTable  string      `yaml:"excel_table"`   // a table Excel knows by name
	NamedRange  string      `yaml:"named_range"`   // a range the workbook names
	Range       string      `yaml:"range"`         // B:E, or B4:E20
	HeaderRows  int         `yaml:"header_rows"`   // how many rows deep, 1 if not said
	EveryRowHas []string    `yaml:"every_row_has"` // a row without these fails the run
	DropRows    []drop      `yaml:"drop_rows"`
	EndsAt      string      `yaml:"ends_at"` // this row and all below are not read
	EndsAtBlank bool        `yaml:"ends_at_blank_row"`
	NullWords   []yaml.Node `yaml:"null_words"`
	Password    struct {
		Env string `yaml:"env"`
	} `yaml:"password"`
}

type column struct {
	Name      string      `yaml:"-"`
	Type      string      `yaml:"type"`
	Header    oneOrMany   `yaml:"header"`
	Column    string      `yaml:"column"`
	Optional  bool        `yaml:"optional"`
	FillDown  bool        `yaml:"fill_down"`
	HeadingIn string      `yaml:"heading_in"`
	Like      string      `yaml:"like"`
	RightOf   string      `yaml:"right_of"`
	NullWords []yaml.Node `yaml:"null_words"`
	Formats   oneOrMany   `yaml:"formats"`
}

type oneOrMany []string

func (o *oneOrMany) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*o = []string{n.Value}
		return nil
	}
	return n.Decode((*[]string)(o))
}

type columns []column

// A column is `name: type`, or `name: {type: ..., header: ...}`. Order is kept.
func (cs *columns) UnmarshalYAML(n *yaml.Node) error {
	for i := 0; i+1 < len(n.Content); i += 2 {
		c := column{}
		if v := n.Content[i+1]; v.Kind == yaml.ScalarNode {
			c.Type = v.Value
		} else {
			raw, _ := yaml.Marshal(v)
			d := yaml.NewDecoder(bytes.NewReader(raw))
			d.KnownFields(true)
			if err := d.Decode(&c); err != nil {
				return fmt.Errorf("column %s: %w", n.Content[i].Value, err)
			}
		}
		if c.Type == "" {
			c.Type = "text"
		}
		if !strings.Contains(" text number date datetime yes_no hours ", " "+c.Type+" ") {
			return fmt.Errorf("column %s: %q is not a type: text, number, date, datetime, yes_no or hours", n.Content[i].Value, c.Type)
		}
		c.Name = n.Content[i].Value
		*cs = append(*cs, c)
	}
	return nil
}

func words(ns []yaml.Node) (out []string) {
	for _, n := range ns {
		out = append(out, n.Value) // so a bare NULL is the word NULL
	}
	return
}

func load(path string) (*pipeline, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parse(b, strings.TrimSuffix(path[strings.LastIndex(path, "/")+1:], ".yaml"))
}

func parse(b []byte, name string) (*pipeline, error) {
	p := &pipeline{Text: string(b), Name: name}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if err := d.Decode(p); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if len(p.Excel.EveryRowHas) == 0 {
		return nil, fmt.Errorf("%s: excel: needs every_row_has, the columns no row of data leaves blank. Without it a total row would load as data", p.Name)
	}
	if slices.Contains(words(p.Excel.NullWords), "") {
		return nil, fmt.Errorf("%s: null_words has an empty entry. A word starting with # needs quotes, as in \"#N/A\"", p.Name)
	}
	if p.Excel.HeaderRows == 0 {
		p.Excel.HeaderRows = 1
	}
	return p, nil
}

// A row to drop: a text in any of its cells, or a text in a column said.
type drop struct {
	any string
	in  map[string]string
}

func (d *drop) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		d.any = n.Value
		return nil
	}
	return n.Decode(&d.in)
}
