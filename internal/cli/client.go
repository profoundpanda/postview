package cli

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/profoundpanda/postview/internal/bundler"
	"github.com/profoundpanda/postview/internal/client"
	"github.com/profoundpanda/postview/internal/credentials"
)

func loginCmd() *cobra.Command {
	var server string
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Sign this machine in to a Postview server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if server == "" {
				if saved, _ := credentials.Load(); saved != nil {
					server = saved.Server
				}
			}
			if server == "" {
				return fmt.Errorf("pass the server address: postview login --server https://artifacts.example.com")
			}
			if !strings.Contains(server, "://") {
				server = "https://" + server
			}
			c := client.New(server, "")
			code := strings.ToLower(rand.Text())
			device, _ := os.Hostname()
			link := c.Server + "/cli/login?" + url.Values{"code": {code}, "device": {device}}.Encode()
			fmt.Printf("Opening your browser to approve this sign-in. Code: %s-%s\n\n  %s\n\n", strings.ToUpper(code[:4]), strings.ToUpper(code[4:8]), link)
			openBrowser(link)
			ctx, cancel := context.WithTimeout(cmd.Context(), 10*time.Minute)
			defer cancel()
			key, user, err := c.PollLogin(ctx, code)
			if err != nil {
				return err
			}
			if err := credentials.Save(&credentials.Credentials{Server: c.Server, APIKey: key, Email: user.Email}); err != nil {
				return err
			}
			fmt.Printf("Signed in as %s.\n", user.Email)
			return nil
		},
	}
	cmd.Flags().StringVar(&server, "server", "", "server address, e.g. https://artifacts.example.com")
	return cmd
}

func logoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Forget this machine's credentials",
		RunE: func(*cobra.Command, []string) error {
			if err := credentials.Remove(); err != nil {
				return err
			}
			fmt.Println("Signed out. Revoke the key from the Connect page if it may have leaked.")
			return nil
		},
	}
}

func whoamiCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Show who this machine is signed in as",
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := authedClient()
			if err != nil {
				return err
			}
			u, err := c.Me(cmd.Context())
			if err != nil {
				return err
			}
			fmt.Printf("%s (%s) on %s\n", u.Email, u.Role, c.Server)
			return nil
		},
	}
}

func publishCmd() *cobra.Command {
	var opts client.PublishOptions
	var overwrite bool
	var build string
	cmd := &cobra.Command{
		Use:   "publish <file or folder>",
		Short: "Publish a file or folder and print its link",
		Example: `  postview publish dashboard.jsx --title "Q3 dashboard"
  postview publish dist --artifact q3-dashboard
  postview publish report.html --access public_password --password s3cret
  postview publish --build "npm run build" dist`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := authedClient()
			if err != nil {
				return err
			}
			if build != "" {
				fmt.Fprintf(os.Stderr, "Running %s\n", build)
				if err := bundler.RunBuild(build, "."); err != nil {
					return fmt.Errorf("build failed: %w", err)
				}
			}
			files, err := bundler.Collect(args[0])
			if err != nil {
				return err
			}
			if len(files) == 0 {
				return fmt.Errorf("%s has no files to publish", args[0])
			}
			if overwrite {
				opts.Mode = "overwrite"
			}
			res, err := c.Publish(cmd.Context(), files, opts, func(msg string) { fmt.Fprintf(os.Stderr, "\r%s", msg) })
			fmt.Fprint(os.Stderr, "\r\033[K")
			if err != nil {
				return err
			}
			verb := "Published"
			if !res.Created {
				verb = map[string]string{"overwrite": "Replaced", "new": "Published"}[res.Mode]
			}
			fmt.Fprintf(os.Stderr, "%s %s v%d (%s, %s)\n", verb, res.Artifact.Title, res.Version.Number, res.Artifact.Kind, res.Artifact.Access)
			fmt.Println(res.URL)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&opts.Artifact, "artifact", "", "slug of an existing artifact to update")
	f.BoolVar(&overwrite, "overwrite", false, "replace the current version instead of adding a new one")
	f.StringVar(&opts.Title, "title", "", "title for a new artifact")
	f.StringVar(&opts.Slug, "slug", "", "link name for a new artifact")
	f.StringVar(&opts.Access, "access", "", "private, internal_view, internal_write, public_password or public (default: the instance's default access)")
	f.StringVar(&opts.Password, "password", "", "password for public_password access")
	f.StringVar(&opts.Message, "message", "", "note describing this version")
	f.StringVar(&opts.Kind, "kind", "", "force the artifact kind")
	f.StringVar(&build, "build", "", "command to run before publishing, e.g. \"npm run build\"")
	return cmd
}

func listCmd() *cobra.Command {
	var mine bool
	cmd := &cobra.Command{
		Use:   "list [search]",
		Short: "List artifacts you can see",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := authedClient()
			if err != nil {
				return err
			}
			query := ""
			if len(args) == 1 {
				query = args[0]
			}
			list, err := c.List(cmd.Context(), mine, query)
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
			fmt.Fprintln(w, "TITLE\tVERSION\tKIND\tACCESS\tUPDATED\tURL")
			for _, a := range list {
				fmt.Fprintf(w, "%s\tv%d\t%s\t%s\t%s\t%s\n", a.Title, a.CurrentVersion, a.Kind, a.Access, a.UpdatedAt.Local().Format("2006-01-02 15:04"), a.URL)
			}
			return w.Flush()
		},
	}
	cmd.Flags().BoolVar(&mine, "mine", false, "only artifacts you own")
	return cmd
}

func authedClient() (*client.Client, error) {
	creds, err := credentials.Load()
	if err != nil {
		return nil, err
	}
	return client.New(creds.Server, creds.APIKey), nil
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	cmd.Start()
}
