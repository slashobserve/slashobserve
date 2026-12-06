package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

const (
	maxKeyBytes  = 4096
	keysPagePath = "keys"
)

type principal struct {
	Name string `json:"name"`
}

func (a *app) loginCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Save a service-account key and the server it belongs to, or sign in as a person",
		Long: "login checks a service-account key against the server and saves both to the CLI config file.\nCreate a key on the server's API keys page (<server>/" + keysPagePath + ").\n" +
			"With --browser it signs you in as a person through your browser instead, for the workspaces, members and install-admins commands, and keeps the saved key.",
		Example: "  observe login --server https://observe.example.com\n  observe login --browser",
		Args:    noArgs,
		RunE:    a.runLogin,
	}
	cmd.Flags().BoolVar(&a.withToken, "with-token", false, "read the key from standard input instead of prompting")
	cmd.Flags().BoolVar(&a.browserLogin, "browser", false, "sign in as a person in the browser instead of saving a key")
	return cmd
}

func (a *app) runLogin(cmd *cobra.Command, _ []string) error {
	if cmd.Flags().Changed("token") {
		return usagef("observe login does not take --token: pipe the key in with --with-token, or omit it to be prompted")
	}
	if a.browserLogin && a.withToken {
		return usagef("observe login --browser reads no key: drop --with-token")
	}
	path, err := configPath()
	if err != nil {
		return err
	}
	saved, err := loadFileConfig(path)
	if err != nil {
		return err
	}
	base, err := normalizeServer(cmp.Or(a.server, os.Getenv(envServer), saved.Server))
	if err != nil {
		return err
	}
	if a.browserLogin {
		return a.runBrowserLogin(cmd.Context(), path, saved, base)
	}
	return a.runKeyLogin(cmd.Context(), path, saved, base)
}

func (a *app) runKeyLogin(ctx context.Context, path string, saved fileConfig, base *url.URL) error {
	a.hintKeysPage(base)
	key, err := a.readKey(ctx)
	if err != nil {
		return err
	}
	c, err := a.clientFor(base, key)
	if err != nil {
		return err
	}
	data, err := c.get(ctx, "me", nil)
	if errors.Is(err, errUnauthorized) {
		return errors.New("the server did not accept that key")
	}
	if err != nil {
		return err
	}
	who, err := decode[principal](data)
	if err != nil {
		return err
	}
	saved.Server, saved.Token = base.String(), key
	if !saved.Person.savedFor(base) {
		saved.Person = nil
	}
	if err := saveFileConfig(path, saved); err != nil {
		return err
	}
	out := a.output()
	if a.json {
		out.body(data)
		return nil
	}
	out.confirm("Signed in to %s as %s", base.String(), text(who.Name))
	return nil
}

func (a *app) hintKeysPage(base *url.URL) {
	if _, interactive := a.interactiveInput(); !interactive || a.withToken || a.json {
		return
	}
	_, _ = fmt.Fprintf(a.std.Err, "Create a key at %s\n", keysPageURL(base))
}

func keysPageURL(base *url.URL) string {
	return base.JoinPath(keysPagePath).String()
}

func (a *app) interactiveInput() (*os.File, bool) {
	file, isFile := a.std.In.(*os.File)
	return file, isFile && term.IsTerminal(int(file.Fd()))
}

func (a *app) readKey(ctx context.Context) (string, error) {
	file, interactive := a.interactiveInput()
	if a.withToken {
		read := func() ([]byte, error) { return io.ReadAll(io.LimitReader(a.std.In, maxKeyBytes+1)) }
		data, err := readInterruptible(ctx, a.std.Err, file, interactive, read)
		if errors.Is(err, errInterrupted) {
			return "", err
		}
		if err != nil {
			return "", fmt.Errorf("read the key from standard input: %w", err)
		}
		return checkKey(string(data))
	}
	if !interactive {
		return "", usagef("standard input is not a terminal: pipe the key in and pass --with-token")
	}
	_, _ = fmt.Fprint(a.std.Err, "Service account key: ")
	data, err := readInterruptible(ctx, a.std.Err, file, true, func() ([]byte, error) { return term.ReadPassword(int(file.Fd())) })
	if err != nil {
		if errors.Is(err, errInterrupted) {
			return "", err
		}
		_, _ = fmt.Fprintln(a.std.Err)
		return "", fmt.Errorf("read the key: %w", err)
	}
	_, _ = fmt.Fprintln(a.std.Err)
	return checkKey(string(data))
}

var errInterrupted = errors.New("interrupted")

func readInterruptible(ctx context.Context, notice io.Writer, file *os.File, interactive bool, read func() ([]byte, error)) ([]byte, error) {
	var saved *term.State
	if interactive {
		saved, _ = term.GetState(int(file.Fd()))
	}
	type result struct {
		data []byte
		err  error
	}
	done := make(chan result, 1)
	go func() {
		data, err := read()
		done <- result{data, err}
	}()
	select {
	case r := <-done:
		return r.data, r.err
	case <-ctx.Done():
		if saved != nil {
			_ = term.Restore(int(file.Fd()), saved)
		}
		_, _ = fmt.Fprintln(notice)
		return nil, errInterrupted
	}
}

func checkKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	switch {
	case key == "":
		return "", usagef("no key given")
	case len(key) > maxKeyBytes:
		return "", usagef("the key is too long")
	case !validToken(key):
		return "", usagef("the key contains characters a key never has")
	}
	return key, nil
}

func (a *app) logoutCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Remove the saved key and person sign-in, and keep the saved server",
		Long:  "logout forgets the saved key and the person sign-in from observe login --browser, and ends that sign-in on the server.\nThe key stays valid on the server until it is revoked.",
		Args:  noArgs,
		RunE:  a.runLogout,
	}
}

func (a *app) runLogout(cmd *cobra.Command, _ []string) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	saved, err := loadFileConfig(path)
	if err != nil {
		return err
	}
	out := a.output()
	switch {
	case saved.Token == "" && saved.Person == nil:
		out.confirm("No saved key")
	default:
		if saved.Person != nil {
			a.endPersonSignIn(cmd.Context(), out, saved.Person)
		}
		hadKey := saved.Token != ""
		saved.Token, saved.Person = "", nil
		if err := saveFileConfig(path, saved); err != nil {
			return err
		}
		if hadKey {
			out.confirm("Signed out; the key stays valid until it is revoked on the server")
		} else {
			out.confirm("Signed out")
		}
	}
	if os.Getenv(envToken) != "" {
		out.notice("%s is still set in the environment", envToken)
	}
	return nil
}
