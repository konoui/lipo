package sflag

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

type FlagType int

func (t FlagType) String() string {
	switch t {
	case TypeRequired:
		return "required"
	case TypeOptional:
		return "optional"
	case typeNotDefined:
		return "not-defined"
	}
	return "unknown"
}

const (
	TypeRequired FlagType = iota + 1
	TypeOptional
	typeNotDefined
)

type Group struct {
	Name        string
	types       map[string]FlagType
	flagSet     *FlagSet
	description string
}

func (g *Group) String() string {
	return g.Name
}

func (g *Group) AddRequired(fg FlagGetter) *Group {
	return g.add(fg, TypeRequired)
}

func (g *Group) AddOptional(fg FlagGetter) *Group {
	return g.add(fg, TypeOptional)
}

func (g *Group) add(fg FlagGetter, typ FlagType) *Group {
	if g.types == nil {
		g.types = make(map[string]FlagType)
	}

	flag := fg.Flag()
	g.types[flag.Name] = typ
	return g
}

func (g *Group) AddDescription(s string) *Group {
	g.description = s
	return g
}

// lookupByType returns flags of the type. The flag of the group name comes first.
func (g *Group) lookupByType(typ FlagType) []*Flag {
	names := slices.SortedFunc(maps.Keys(g.types), func(a, b string) int {
		switch g.Name {
		case a:
			return -1
		case b:
			return 1
		}
		return strings.Compare(a, b)
	})

	flags := []*Flag{}
	for _, name := range names {
		if g.types[name] == typ {
			flags = append(flags, g.lookup(name))
		}
	}
	return flags
}

// lookup returns a Flag if the flag name is registered in the group and the flag set
func (g *Group) lookup(name string) *Flag {
	_, ok := g.types[name]
	if ok {
		return g.flagSet.lookup(name)
	}
	return nil
}

func (g *Group) seen(name string) bool {
	_, o := g.flagSet.seen[name]
	_, k := g.types[name]
	return o && k
}

// nonGroupFlagNames returns flag name not belonging to the flag group.
func (g *Group) nonGroupFlagNames() []string {
	diff := []string{}
	for name := range g.flagSet.seen {
		_, exist := g.types[name]
		if !exist {
			diff = append(diff, name)
		}
	}
	return diff
}

func LookupGroup(groups ...*Group) (*Group, error) {
	found := []*Group{}
	errs := []error{}
	names := []string{}
	for _, group := range groups {
		if group.lookup(group.Name) != nil {
			names = append(names, "-"+group.Name)
		}
		if !group.flagSet.parsed {
			return nil, fmt.Errorf("must call FlagSet.Parse() before LookupGroup()")
		}
		if err := group.validate(); err == nil {
			found = append(found, group)
		} else {
			errs = append(errs, err)
		}
	}

	if len(found) == 0 {
		// report errors of the groups whose flag of the group name is specified
		errs = slices.DeleteFunc(errs, func(err error) bool { return errors.Is(err, errGroupNotSpecified) })
		if len(errs) > 0 {
			return nil, errors.Join(errs...)
		}
		return nil, fmt.Errorf("one of %s must be specified", strings.Join(names, ", "))
	}
	if len(found) > 1 {
		return nil, fmt.Errorf("found multiple flag groups: %v", found)
	}
	return found[0], nil
}

const fmtRequiredNotFound = "%s: -%s is required"
const fmtUndefinedFound = "%s: %v are undefined"

// errGroupNotSpecified means the flag of the group name is not specified
var errGroupNotSpecified = errors.New("the group is not specified")

func (g *Group) validate() error {
	hasUnique := g.lookup(g.Name) != nil
	if hasUnique && !g.seen(g.Name) {
		return fmt.Errorf("%s: %w", g.Name, errGroupNotSpecified)
	}

	flags := g.lookupByType(TypeRequired)
	for _, flag := range flags {
		if !g.seen(flag.Name) {
			return fmt.Errorf(fmtRequiredNotFound, g.Name, flag.Name)
		}
	}

	diff := g.nonGroupFlagNames()
	if len(diff) > 0 {
		return fmt.Errorf(fmtUndefinedFound, g.Name, diff)
	}

	return nil
}

func UsageFunc(groups ...*Group) func() string {
	return func() string {
		var b strings.Builder
		for _, g := range groups {
			b.WriteString("\n")
			b.WriteString(g.Usage())
		}
		return b.String()
	}
}

func (g *Group) Usage() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s:", g.Name)
	b.WriteString(strings.ReplaceAll(g.description, "\n", "\n  "))
	b.WriteString("\n")
	flags := make([]*Flag, 0, len(g.types))
	for k := range g.types {
		flags = append(flags, g.lookup(k))
	}

	// sort by flag type
	slices.SortFunc(flags, func(a, b *Flag) int {
		return cmp.Or(
			cmp.Compare(g.types[a.Name], g.types[b.Name]),
			strings.Compare(a.Name, b.Name),
		)
	})

	for _, flag := range flags {
		buildFlagUsage(&b, flag, g.types[flag.Name])
	}
	return b.String()
}
