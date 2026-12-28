package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/notify"
	"github.com/chaosnicky/menuly/services/api/internal/ordering"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

const adminUsage = "usage: menuly admin invite-platform-owner --email <email> --name <full name> [--force-local]\n" +
	"       menuly admin break-glass totp-reset --email <email> --issue <number> --reason <text> [--force-local]\n" +
	"       menuly admin mark-being-made --line <id> [--force-local]"

// platformOwnerRole is the role the recovery commands invite into; the
// command is named for it (D-50). The access checks never use the key.
const platformOwnerRole = "platform_owner"

// breakGlassResetBy is the reset_by of auth.totp_reset for a command (a
// Platform Owner's reset has the user ID).
const breakGlassResetBy = "break_glass"

// maxIssueNumber is the largest issue number of the event schema (9 digits).
const maxIssueNumber = 999_999_999

var errLocalRefused = errors.New("refused in the local environment: pass --force-local to run it against a local database")

// admin runs `menuly admin <command> ...`, the Platform Owner recovery
// commands of the D-50 procedure. They open app_platform (the only commands
// besides the worker that do), write events with source cli and print IDs,
// never an email or a token.
func admin(ctx context.Context, cfg config.Config, args []string, out io.Writer) error {
	switch {
	case len(args) >= 1 && args[0] == "invite-platform-owner":
		return invitePlatformOwner(ctx, cfg, args[1:], out)
	case len(args) >= 2 && args[0] == "break-glass" && args[1] == "totp-reset":
		return breakGlassTOTPReset(ctx, cfg, args[2:], out)
	case len(args) >= 1 && args[0] == "mark-being-made":
		return markBeingMade(ctx, cfg, args[1:], out)
	}
	return usageError(adminUsage)
}

// adminFlags parses flags that must be followed by no argument.
func adminFlags(name string, args []string, setup func(*flag.FlagSet)) (*flag.FlagSet, *bool, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	force := fs.Bool("force-local", false, "run in the local environment")
	setup(fs)
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return nil, nil, usageError(adminUsage)
	}
	return fs, force, nil
}

// guardLocal refuses a local run unless it was forced, so a command typed in a
// development shell never reaches a database by accident.
func guardLocal(cfg config.Config, force bool) error {
	if cfg.Env == config.EnvLocal && !force {
		return errLocalRefused
	}
	return cfg.RequireDatabase()
}

// invitePlatformOwner creates the invited Platform Owner and queues the
// invitation email, which the worker sends (the first Platform Owner, or the
// replacement of a lost one, when no Platform Owner can invite). It prints
// "user.invited <user_id> <invitation_id>".
func invitePlatformOwner(ctx context.Context, cfg config.Config, args []string, out io.Writer) error {
	var email, name string
	_, force, err := adminFlags("invite-platform-owner", args, func(fs *flag.FlagSet) {
		fs.StringVar(&email, "email", "", "the invitee's email")
		fs.StringVar(&name, "name", "", "the invitee's full name")
	})
	if err != nil {
		return err
	}
	if strings.TrimSpace(email) == "" || strings.TrimSpace(name) == "" {
		return usageError(adminUsage)
	}
	if err := guardLocal(cfg, *force); err != nil {
		return err
	}

	pools, err := db.Open(ctx, cfg, db.Sizes{Platform: 2})
	if err != nil {
		return err
	}
	defer pools.Close()
	queue, err := notify.NewQueue(pools.Platform)
	if err != nil {
		return err
	}
	users := &identity.InternalUsers{Pool: pools.Platform, Sessions: &identity.Sessions{}, EnqueueAuthEmail: queue.Enqueue}

	ctx = audit.WithSource(ctx, "cli")
	var inv identity.InternalInvitation
	err = db.InTx(ctx, pools.Platform, func(tx pgx.Tx) (err error) {
		inv, err = users.InviteTx(ctx, tx, uuid.Nil, identity.InviteInternalInput{Email: email, FullName: name, Role: platformOwnerRole})
		return err
	})
	if errors.Is(err, identity.ErrInvalidEmail) || errors.Is(err, identity.ErrInvalidName) {
		return usageError(adminUsage)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "user.invited %s %s\n", inv.UserID, inv.InvitationID)
	return err
}

// breakGlassTOTPReset resets a user's second factor when no Platform Owner can
// (D-50): it removes the factor and recovery codes, revokes every session and
// records auth.break_glass_used (operator issue-<n>, the GitHub issue that
// authorises the operation) and auth.totp_reset (reset_by break_glass) in one
// transaction. It prints "auth.totp_reset <user_id> issue-<n>".
func breakGlassTOTPReset(ctx context.Context, cfg config.Config, args []string, out io.Writer) error {
	var email, issue, reason string
	_, force, err := adminFlags("break-glass totp-reset", args, func(fs *flag.FlagSet) {
		fs.StringVar(&email, "email", "", "the user's email")
		fs.StringVar(&issue, "issue", "", "the number of the GitHub issue that records the operation")
		fs.StringVar(&reason, "reason", "", "why the break-glass procedure is used")
	})
	if err != nil {
		return err
	}
	n, convErr := strconv.ParseUint(issue, 10, 32)
	// At most 9 digits: the operator pattern of auth.break_glass_used.
	if strings.TrimSpace(email) == "" || convErr != nil || n == 0 || n > maxIssueNumber || strings.TrimSpace(reason) == "" {
		return usageError(adminUsage)
	}
	operator := "issue-" + strconv.FormatUint(n, 10)
	if err := guardLocal(cfg, *force); err != nil {
		return err
	}

	pools, err := db.Open(ctx, cfg, db.Sizes{Platform: 2})
	if err != nil {
		return err
	}
	defer pools.Close()
	users := &identity.InternalUsers{Pool: pools.Platform, Sessions: &identity.Sessions{}}

	ctx = audit.WithSource(ctx, "cli")
	var userID fmt.Stringer
	err = db.InTx(ctx, pools.Platform, func(tx pgx.Tx) error {
		id, err := identity.UserIDByEmail(ctx, tx, email)
		if err != nil {
			return fmt.Errorf("find the user: %w", err)
		}
		userID = id
		if err := identity.RecordBreakGlass(ctx, tx, id, operator, reason); err != nil {
			if errors.Is(err, identity.ErrInvalidText) {
				return usageError(adminUsage)
			}
			return err
		}
		return users.ResetTOTPTx(ctx, tx, id, breakGlassResetBy, identity.MethodBreakGlass)
	})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "auth.totp_reset %s %s\n", userID, operator)
	return err
}

// markBeingMade marks a dish of a test restaurant as being made, which the
// Kitchen screen task will do from the screen. It prints "order_line.being_made
// <line_id>".
func markBeingMade(ctx context.Context, cfg config.Config, args []string, out io.Writer) error {
	var line string
	_, force, err := adminFlags("mark-being-made", args, func(fs *flag.FlagSet) {
		fs.StringVar(&line, "line", "", "the ID of the order line")
	})
	if err != nil {
		return err
	}
	id, err := uuid.Parse(line)
	if err != nil {
		return usageError(adminUsage)
	}
	if err := guardLocal(cfg, *force); err != nil {
		return err
	}
	pools, err := db.Open(ctx, cfg, db.Sizes{Platform: 2})
	if err != nil {
		return err
	}
	defer pools.Close()
	err = db.InTx(ctx, pools.Platform, func(tx pgx.Tx) error {
		return ordering.MarkBeingMade(ctx, tx, id)
	})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "order_line.being_made %s\n", id)
	return err
}
