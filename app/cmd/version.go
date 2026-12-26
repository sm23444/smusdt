package cmd

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
	"smusdt/app"
)

var Version = &cli.Command{
	Name:  "version",
	Usage: "显示版本信息",
	Action: func(ctx context.Context, cmd *cli.Command) error {
		fmt.Println("smusdt 版本：" + app.Version)

		return nil
	},
}
