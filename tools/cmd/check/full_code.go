package main

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// fullCode checks every covered Go module when affected ownership is unknown.
func fullCode(ctx context.Context, o options, p plan) error {
	var builds plan
	for _, m := range modules() {
		for _, pattern := range m.patterns {
			builds.Targets = append(builds.Targets, target{Module: m.dir, Package: pattern})
		}
	}
	var failures []error
	for _, phase := range []string{"build", "fmt-check", "lint", "tidy-check", "security", "limits"} {
		if err := ctx.Err(); err != nil {
			return errors.Join(errors.Join(failures...), err)
		}
		start := time.Now()
		var err error
		switch phase {
		case "build":
			err = packagePhase(ctx, o.root, builds, "build", "", "")
		case "security":
			err = security(ctx, o.root, p)
		case "limits":
			err = recipe(ctx, o.root, "limits", "--base", p.Base)
		default:
			err = recipe(ctx, o.root, phase)
		}
		timing(phase, start, err)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", phase, err))
			if !o.keep {
				return errors.Join(errors.Join(failures...), ctx.Err())
			}
		}
	}
	return errors.Join(errors.Join(failures...), ctx.Err())
}
