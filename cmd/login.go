package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/fatih/color"
	"github.com/pachimsh/cli/internal/api"
	"github.com/pachimsh/cli/internal/browser"
	"github.com/pachimsh/cli/internal/config"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var (
	loginTokenFlag        string
	loginWithPasswordFlag bool
	loginNoBrowserFlag    bool
)

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Authenticate with your Pachim account",
	Long: `Sign in to Pachim.

By default a browser window opens where you approve this device from your
Pachim panel (no password is typed in the terminal).

For CI or servers, use a workspace API key instead:
  pachim login --token <key>
or set the PACHIM_TOKEN environment variable (nothing is saved to disk).`,
	RunE: runLogin,
}

func init() {
	loginCmd.Flags().StringVar(&loginTokenFlag, "token", "", "Workspace API key to use instead of browser login")
	loginCmd.Flags().BoolVar(&loginNoBrowserFlag, "no-browser", false, "Do not try to open a browser; only print the link")
	loginCmd.Flags().BoolVar(&loginWithPasswordFlag, "with-password", false, "Sign in with email and password (deprecated)")
	_ = loginCmd.Flags().MarkHidden("with-password")
}

func runLogin(cmd *cobra.Command, args []string) error {
	profile := resolveProfile()

	if token := strings.TrimSpace(loginTokenFlag); token != "" {
		return loginWithToken(profile, token)
	}

	if loginWithPasswordFlag {
		color.Yellow("Password login is deprecated. Run `pachim login` to sign in with your browser.")
		return loginWithPassword(profile)
	}

	client := api.NewClient(resolveBaseURL(), "")

	hostname, _ := os.Hostname()
	device, err := client.RequestDeviceCode(hostname, CurrentVersion())
	if errors.Is(err, api.ErrDeviceFlowUnsupported) {
		color.Yellow("This server does not support browser login yet; falling back to email and password.")
		return loginWithPassword(profile)
	}
	if err != nil {
		return failAPI("Could not start login", err)
	}

	fmt.Println()
	fmt.Printf("Your confirmation code: %s\n", color.New(color.Bold, color.FgCyan).Sprint(device.UserCode))
	fmt.Println("Check that the same code is shown in the browser before you approve.")
	fmt.Println()

	url := device.VerificationURIComplete
	if url == "" {
		url = device.VerificationURI
	}

	if loginNoBrowserFlag {
		fmt.Printf("Open this link to continue:\n  %s\n\n", url)
	} else if err := browser.Open(url); err != nil {
		fmt.Printf("Open this link to continue:\n  %s\n\n", url)
	} else {
		fmt.Printf("Opening your browser...\nIf it does not open, visit:\n  %s\n\n", url)
	}

	color.Yellow("Waiting for approval in the browser (Ctrl+C to cancel)...")

	loginResp, err := pollForApproval(client, device)
	if err != nil {
		return &exitError{Code: ExitAuth, Msg: "Login failed", Err: err}
	}

	return saveLogin(profile, &config.Credentials{
		Token: loginResp.Token,
		Email: loginResp.User.Email,
		Name:  loginResp.User.Name,
	})
}

func pollForApproval(client *api.Client, device *api.DeviceCode) (*api.LoginResponse, error) {
	interval := time.Duration(device.Interval) * time.Second
	deadline := time.Now().Add(time.Duration(device.ExpiresIn) * time.Second)
	if device.ExpiresIn <= 0 {
		deadline = time.Now().Add(10 * time.Minute)
	}

	for time.Now().Before(deadline) {
		time.Sleep(interval)

		resp, err := client.PollDeviceToken(device.DeviceCode)
		if err == nil {
			return resp, nil
		}

		var deviceErr *api.DeviceError
		if !errors.As(err, &deviceErr) {
			return nil, err
		}

		switch deviceErr.Code {
		case "authorization_pending":
			continue
		case "slow_down":
			interval += 5 * time.Second
		case "access_denied":
			return nil, fmt.Errorf("the request was denied in the browser")
		default:
			return nil, fmt.Errorf("%s", deviceErr.Error())
		}
	}

	return nil, fmt.Errorf("the login request expired. Run `pachim login` again")
}

func loginWithToken(profile, token string) error {
	client := api.NewClient(resolveBaseURL(), token)

	user, err := client.GetUser()
	if err != nil {
		return &exitError{Code: exitCodeFor(err), Msg: "That token was not accepted", Err: err}
	}

	return saveLogin(profile, &config.Credentials{
		Token: token,
		Email: user.Email,
		Name:  user.Name,
	})
}

func loginWithPassword(profile string) error {
	reader := bufio.NewReader(os.Stdin)

	fmt.Print("Email: ")
	email, _ := reader.ReadString('\n')
	email = strings.TrimSpace(email)

	if email == "" {
		return fmt.Errorf("email is required")
	}

	fmt.Print("Password: ")
	passwordBytes, err := term.ReadPassword(int(syscall.Stdin))
	if err != nil {
		return fmt.Errorf("failed to read password: %w", err)
	}
	fmt.Println()

	password := string(passwordBytes)
	if password == "" {
		return fmt.Errorf("password is required")
	}

	client := api.NewClient(resolveBaseURL(), "")

	color.Yellow("Authenticating...")

	loginResp, err := client.Login(email, password)
	if err != nil {
		return &exitError{Code: ExitAuth, Msg: "Login failed", Err: err}
	}

	return saveLogin(profile, &config.Credentials{
		Token: loginResp.Token,
		Email: loginResp.User.Email,
		Name:  loginResp.User.Name,
	})
}

func saveLogin(profile string, creds *config.Credentials) error {
	if err := config.SaveCredentials(profile, creds); err != nil {
		return fmt.Errorf("failed to save credentials: %w", err)
	}

	color.Green("✓ Logged in as %s (%s)", creds.Name, creds.Email)
	if profile != "default" {
		color.Cyan("  Profile: %s", profile)
	}

	return nil
}
