package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/AmadlaOrg/waiter-systemd/systemd"
	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

const (
	appName = "waiter-systemd"
	version = "1.0.0"
)

var rootCmd = &cobra.Command{
	Use:     appName,
	Short:   "Waiter engine plugin for managing native binaries via systemd",
	Version: version,
}

var (
	infoOutputFlag string
	infoHeryFlag   bool
)

var infoCmd = &cobra.Command{
	Use:   "info",
	Short: "Show plugin metadata",
	Run: func(cmd *cobra.Command, args []string) {
		metadata := map[string]any{
			"name":    appName,
			"version": version,
			"engine":  "systemd",
			"type":    "engine",
			"supports": []string{
				"amadla.org/entity/service@^v1.0.0",
			},
			"description": "Manages native binaries as systemd services",
		}
		if err := writeInfoOutput(os.Stdout, infoOutputFlag, infoHeryFlag, metadata); err != nil {
			fmt.Fprintf(os.Stderr, "Error encoding metadata: %v\n", err)
			os.Exit(1)
		}
	},
}

type heryEnvelope struct {
	Type string `json:"_type" yaml:"_type"`
	Body any    `json:"_body" yaml:"_body"`
}

func writeInfoOutput(w io.Writer, format string, hery bool, data map[string]any) error {
	if hery {
		return writeHeryOutput(w, format, data)
	}

	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(data)
	case "yaml":
		bytes, err := yaml.Marshal(data)
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(w, string(bytes))
		return err
	default:
		table := tablewriter.NewWriter(w)
		table.Header("Field", "Value")
		table.Append("Name", fmt.Sprint(data["name"]))
		table.Append("Version", fmt.Sprint(data["version"]))
		table.Append("Engine", fmt.Sprint(data["engine"]))
		if t, ok := data["type"]; ok {
			table.Append("Type", fmt.Sprint(t))
		}
		table.Append("Description", fmt.Sprint(data["description"]))
		if supports, ok := data["supports"].([]string); ok {
			table.Append("Supports", strings.Join(supports, "\n"))
		}
		table.Render()
		return nil
	}
}

func writeHeryOutput(w io.Writer, format string, data map[string]any) error {
	envelope := heryEnvelope{
		Type: "amadla.org/entity/tools/info@v1.0.0",
		Body: data,
	}

	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(envelope)
	case "table":
		fmt.Fprintf(w, "_type: %s\n\n", envelope.Type)
		table := tablewriter.NewWriter(w)
		table.Header("Field", "Value")
		table.Append("Name", fmt.Sprint(data["name"]))
		table.Append("Version", fmt.Sprint(data["version"]))
		table.Append("Engine", fmt.Sprint(data["engine"]))
		if t, ok := data["type"]; ok {
			table.Append("Type", fmt.Sprint(t))
		}
		table.Append("Description", fmt.Sprint(data["description"]))
		if supports, ok := data["supports"].([]string); ok {
			table.Append("Supports", strings.Join(supports, "\n"))
		}
		table.Render()
		return nil
	default:
		bytes, err := yaml.Marshal(envelope)
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(w, string(bytes))
		return err
	}
}

var (
	deployFilePath string
	deployName     string
	deployPort     int

	deployCmd = &cobra.Command{
		Use:   "deploy",
		Short: "Deploy a native binary as a systemd service",
		RunE:  runDeploy,
	}
)

var stopCmd = &cobra.Command{
	Use:   "stop <name>",
	Short: "Stop a systemd service",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		mgr := systemd.New()
		if err := mgr.Stop(args[0]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "Service %q stopped\n", args[0])
		return nil
	},
}

var startCmd = &cobra.Command{
	Use:   "start <name>",
	Short: "Start a systemd service",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		mgr := systemd.New()
		if err := mgr.Start(args[0]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "Service %q started\n", args[0])
		return nil
	},
}

var statusCmd = &cobra.Command{
	Use:   "status <name>",
	Short: "Show service status",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		mgr := systemd.New()
		result, err := mgr.Status(args[0])
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		return systemd.OutputJSON(result)
	},
}

func init() {
	deployCmd.Flags().StringVarP(&deployFilePath, "file", "f", "", "Input data file (JSON or YAML; use '-' for stdin)")
	deployCmd.Flags().StringVar(&deployName, "name", "", "Service name override")
	deployCmd.Flags().IntVar(&deployPort, "port", 0, "Service port override")
	_ = deployCmd.MarkFlagRequired("file")

	infoCmd.Flags().StringVarP(&infoOutputFlag, "output", "o", "table", "Output format: table, json, yaml")
	infoCmd.Flags().BoolVar(&infoHeryFlag, "hery", false, "Wrap output in HERY envelope (_type, _body)")

	rootCmd.AddCommand(infoCmd)
	rootCmd.AddCommand(deployCmd)
	rootCmd.AddCommand(stopCmd)
	rootCmd.AddCommand(startCmd)
	rootCmd.AddCommand(statusCmd)
}

// entityInput represents the service entity format.
type entityInput struct {
	Type    string      `json:"_type" yaml:"_type"`
	Extends string      `json:"_extends" yaml:"_extends"`
	Meta    any         `json:"_meta" yaml:"_meta"`
	Body    *entityBody `json:"_body" yaml:"_body"`
}

type entityBody struct {
	Name             string            `json:"name" yaml:"name"`
	ExecStart        string            `json:"exec_start" yaml:"exec_start"`
	WorkingDirectory string            `json:"working_directory" yaml:"working_directory"`
	User             string            `json:"user" yaml:"user"`
	Group            string            `json:"group" yaml:"group"`
	Environment      map[string]string `json:"environment" yaml:"environment"`
	Port             int               `json:"port" yaml:"port"`
	Restart          string            `json:"restart" yaml:"restart"`
	RestartSec       int               `json:"restart_sec" yaml:"restart_sec"`
	Description      string            `json:"description" yaml:"description"`
	After            string            `json:"after" yaml:"after"`
	Type             string            `json:"type" yaml:"type"`
	PIDFile          string            `json:"pid_file" yaml:"pid_file"`
	ExecStartPre     string            `json:"exec_start_pre" yaml:"exec_start_pre"`
	ExecStartPost    string            `json:"exec_start_post" yaml:"exec_start_post"`
	ExecStop         string            `json:"exec_stop" yaml:"exec_stop"`
	LimitNOFILE      int               `json:"limit_nofile" yaml:"limit_nofile"`
	MemoryMax        string            `json:"memory_max" yaml:"memory_max"`
	CPUQuota         string            `json:"cpu_quota" yaml:"cpu_quota"`
}

func runDeploy(cmd *cobra.Command, args []string) error {
	var input io.Reader

	if deployFilePath == "-" {
		input = os.Stdin
	} else {
		f, err := os.Open(deployFilePath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: cannot open file: %v\n", err)
			os.Exit(2)
		}
		defer f.Close()
		input = f
	}

	data, err := io.ReadAll(input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot read input: %v\n", err)
		os.Exit(2)
	}

	config, err := parseEntityToConfig(data)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot parse input: %v\n", err)
		os.Exit(2)
	}

	// Apply overrides
	if deployName != "" {
		config.Name = deployName
	}
	if deployPort > 0 {
		config.Port = deployPort
	}

	mgr := systemd.New()
	result, err := mgr.Deploy(config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	return systemd.OutputJSON(result)
}

// parseEntityToConfig parses a service entity input (JSON or YAML) into a ServiceConfig.
func parseEntityToConfig(data []byte) (*systemd.ServiceConfig, error) {
	var entity entityInput

	// Try JSON first
	if err := json.Unmarshal(data, &entity); err != nil {
		// Fall back to YAML
		if err := yaml.Unmarshal(data, &entity); err != nil {
			return nil, fmt.Errorf("input is neither valid JSON nor YAML: %w", err)
		}
	}

	if entity.Body == nil {
		return nil, fmt.Errorf("input missing _body field")
	}

	body := entity.Body
	config := &systemd.ServiceConfig{
		Name:             body.Name,
		ExecStart:        body.ExecStart,
		WorkingDirectory: body.WorkingDirectory,
		User:             body.User,
		Group:            body.Group,
		Environment:      body.Environment,
		Port:             body.Port,
		Restart:          body.Restart,
		RestartSec:       body.RestartSec,
		Description:      body.Description,
		After:            body.After,
		Type:             body.Type,
		PIDFile:          body.PIDFile,
		ExecStartPre:     body.ExecStartPre,
		ExecStartPost:    body.ExecStartPost,
		ExecStop:         body.ExecStop,
		LimitNOFILE:      body.LimitNOFILE,
		MemoryMax:        body.MemoryMax,
		CPUQuota:         body.CPUQuota,
	}

	return config, nil
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(2)
	}
}
