package cmd

import (
	"fmt"
	"strings"

	"github.com/ElmerMosquera2/cssh/desk/cssh/internal/gitbind"
	"github.com/ElmerMosquera2/cssh/desk/cssh/internal/profile"
	"github.com/spf13/cobra"
)

var (
	adoptRepo   string
	adoptDryRun bool
)

var adoptCmd = &cobra.Command{
	Use:   "adopt <perfil>",
	Short: "Configura un repositorio Git existente con un perfil",
	Long: `Adopta un repositorio Git ya clonado atándolo a un perfil existente de CSSH.
Configura localmente en .git/config las propiedades core.sshCommand, user.name y user.email.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		target := strings.TrimSpace(args[0])
		if target == "" {
			return fmt.Errorf("el nombre del perfil no puede estar vacío")
		}

		cfg, err := profile.Load()
		if err != nil {
			return err
		}

		p, err := cfg.Resolve(target)
		if err != nil {
			return err
		}

		return gitbind.Adopt(gitbind.AdoptOptions{
			Profile: p,
			RepoDir: adoptRepo,
			DryRun:  adoptDryRun,
			Stdout:  cmd.OutOrStdout(),
			Stderr:  cmd.ErrOrStderr(),
		})
	},
}

func init() {
	profileCmd.AddCommand(adoptCmd)
	adoptCmd.Flags().StringVar(&adoptRepo, "repo", ".", "ruta del repositorio Git a configurar")
	adoptCmd.Flags().BoolVar(&adoptDryRun, "dry-run", false, "mostrar comandos sin ejecutar")
}
