package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/AmeenKhan12345/Eventrail/internal/account"
	"github.com/AmeenKhan12345/Eventrail/internal/platform/postgres"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv("DATABASE_URL")))
}

func run(args []string, stdout, stderr io.Writer, databaseURL string) int {
	if len(args) < 1 {
		printUsage(stderr)
		return 1
	}
	cmd := args[0]
	switch cmd {
	case "promote-operator", "demote-operator":
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", cmd)
		printUsage(stderr)
		return 1
	}

	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	emailFlag := fs.String("email", "", "user email to promote or demote")
	if err := fs.Parse(args[1:]); err != nil {
		return 1
	}
	email := strings.TrimSpace(strings.ToLower(*emailFlag))
	if email == "" {
		fmt.Fprintln(stderr, "--email is required")
		return 1
	}
	if databaseURL == "" {
		fmt.Fprintln(stderr, "DATABASE_URL is required")
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := postgres.NewPool(ctx, databaseURL)
	if err != nil {
		fmt.Fprintf(stderr, "connect database: %v\n", err)
		return 1
	}
	defer pool.Close()

	store := account.NewStore(pool)
	wantOperator := cmd == "promote-operator"
	user, err := store.SetOperatorByEmail(ctx, email, wantOperator)
	if err != nil {
		if errors.Is(err, account.ErrNotFound) {
			fmt.Fprintf(stderr, "no user with email %q\n", email)
			return 1
		}
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return 1
	}
	if wantOperator {
		fmt.Fprintf(stdout, "promoted %s to operator (user_id=%s tenant_id=%s)\n", user.Email, user.ID, user.TenantID)
	} else {
		fmt.Fprintf(stdout, "demoted %s from operator (user_id=%s tenant_id=%s)\n", user.Email, user.ID, user.TenantID)
	}
	return 0
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  admin promote-operator --email user@example.com")
	fmt.Fprintln(w, "  admin demote-operator --email user@example.com")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Requires DATABASE_URL. There is no HTTP route that sets is_operator.")
}
