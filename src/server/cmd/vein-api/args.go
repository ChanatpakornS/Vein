package main

import (
	"errors"
	"fmt"
	"strings"
)

// A command's error for an argument it does not expect names the command
// and the argument's position, counted from 1 for the first word after
// vein-api, and never the argument: one typed or pasted by mistake may be a
// connection URL with its password, and errors go to logs (AC-71).

// errHelp is parseFlags' answer to -h or -help.
var errHelp = errors.New("help asked for")

// unexpectedArg returns the error for argument pos, which command does not
// expect; why says what is wrong with it without quoting it.
func unexpectedArg(command string, pos int, why string) error {
	return fmt.Errorf("%s: argument %d %s", command, pos, why)
}

// stringFlag is a flag a command takes, and where its value goes.
type stringFlag struct {
	name  string
	value *string
}

// parseFlags reads args, the words after command, the first of which is
// argument first, as string flags in the forms package flag reads: -name
// value or -name=value, with one dash or two; a repeated flag's last value
// wins, and "--" ends the flags. It refuses, by position, a word that is not
// a flag, a flag that is not one of flags, a flag with no value after it,
// and any word after "--". -h and -help return errHelp.
func parseFlags(command string, args []string, first int, flags []stringFlag) error {
	takesFlagsOnly := "is unexpected; " + command + " takes flags only"
	for i := 0; i < len(args); i++ {
		pos, arg := first+i, args[i]
		if arg == "--" {
			if i+1 < len(args) {
				return unexpectedArg(command, pos+1, takesFlagsOnly)
			}
			return nil
		}
		name, ok := strings.CutPrefix(arg, "-")
		if !ok || name == "" {
			return unexpectedArg(command, pos, takesFlagsOnly)
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(name, "-"), "=")
		var dst *string
		for _, f := range flags {
			if f.name == name {
				dst = f.value
			}
		}
		switch {
		case dst == nil && (name == "h" || name == "help"):
			return errHelp
		case dst == nil:
			return unexpectedArg(command, pos, "is not one of its flags, which are "+flagList(flags))
		case !hasValue && i+1 == len(args):
			return unexpectedArg(command, pos, "is a flag with no value after it")
		case !hasValue:
			i++
			value = args[i]
		}
		*dst = value
	}
	return nil
}

// flagList returns flags' names as a sentence: "-a, -b and -c".
func flagList(flags []stringFlag) string {
	names := make([]string, len(flags))
	for i, f := range flags {
		names[i] = "-" + f.name
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
