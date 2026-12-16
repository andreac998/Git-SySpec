package cli

import (
	"strconv"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/errs"
	"github.com/andreac998/Git-SySpec/internal/security"
)

// FlagSpec describes a single accepted CLI option for strict validation.
type FlagSpec struct {
	Name       string
	IsBool     bool
	Repeatable bool
}

// ParsedFlags holds validated flag values and positional arguments.
type ParsedFlags struct {
	Bools       map[string]bool
	Strings     map[string]string
	Multi       map[string][]string
	Positionals []string
}

// ParseFlags strictly parses subcommand arguments in any position, respects "--",
// rejects unknown flags or missing values with INVALID_ARGUMENT, and checks NUL bytes.
func ParseFlags(args []string, specs []FlagSpec) (*ParsedFlags, error) {
	byName := make(map[string]FlagSpec, len(specs))
	for _, s := range specs {
		byName[s.Name] = s
	}

	pf := &ParsedFlags{
		Bools:   make(map[string]bool),
		Strings: make(map[string]string),
		Multi:   make(map[string][]string),
	}

	endOfFlags := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if err := security.ValidateSafeArg("argument", arg); err != nil {
			return nil, err
		}
		if endOfFlags {
			pf.Positionals = append(pf.Positionals, arg)
			continue
		}
		if arg == "--" {
			endOfFlags = true
			continue
		}
		if !strings.HasPrefix(arg, "--") {
			if strings.HasPrefix(arg, "-") && len(arg) > 1 {
				return nil, errs.New(errs.ErrInvalidArgument, "unknown or malformed short flag: "+arg)
			}
			pf.Positionals = append(pf.Positionals, arg)
			continue
		}

		name := arg
		hasInlineVal := false
		inlineVal := ""
		if eq := strings.IndexByte(arg, '='); eq >= 0 {
			name = arg[:eq]
			inlineVal = arg[eq+1:]
			hasInlineVal = true
		}

		spec, ok := byName[name]
		if !ok {
			return nil, errs.New(errs.ErrInvalidArgument, "unknown flag: "+name)
		}

		if spec.IsBool {
			if hasInlineVal {
				b, err := strconv.ParseBool(inlineVal)
				if err != nil {
					return nil, errs.New(errs.ErrInvalidArgument, "invalid boolean value for "+name+": "+inlineVal)
				}
				pf.Bools[name] = b
			} else {
				pf.Bools[name] = true
			}
			continue
		}

		var val string
		if hasInlineVal {
			val = inlineVal
		} else {
			if i+1 >= len(args) {
				return nil, errs.New(errs.ErrInvalidArgument, "missing value for flag "+name)
			}
			i++
			val = args[i]
			if err := security.ValidateSafeArg(name, val); err != nil {
				return nil, err
			}
		}

		if spec.Repeatable {
			pf.Multi[name] = append(pf.Multi[name], val)
		} else {
			pf.Strings[name] = val
		}
	}

	return pf, nil
}

// ParseTimeoutSeconds parses an optional --timeout flag (in seconds).
func (p *ParsedFlags) ParseTimeoutSeconds() (int, error) {
	raw := strings.TrimSpace(p.Strings["--timeout"])
	if raw == "" {
		return 0, nil
	}
	sec, err := strconv.Atoi(raw)
	if err != nil || sec <= 0 {
		return 0, errs.New(errs.ErrInvalidArgument, "--timeout must be a positive integer (seconds)")
	}
	return sec, nil
}

// ResolveSingleSpecArg resolves a specification argument from either --spec or a single positional argument.
func ResolveSingleSpecArg(flagVal string, positionals []string) (string, error) {
	if len(positionals) > 1 {
		return "", errs.New(errs.ErrInvalidArgument, "unexpected positional argument: "+positionals[1])
	}
	if len(positionals) == 1 {
		if strings.TrimSpace(flagVal) != "" {
			return "", errs.New(errs.ErrInvalidArgument, "cannot specify both --spec and positional spec argument")
		}
		return positionals[0], nil
	}
	return flagVal, nil
}
