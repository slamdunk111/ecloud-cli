// Plan C 扩展 / pc-mkdir — 仅用于 E2E 创建临时目录
package command

import (
	"fmt"

	"github.com/tickstep/cloudpan189-api/cloudpan"
	"github.com/urfave/cli"
)

func executeMkdir(pc *cloudpan.PanClient, parentID, dirName string) (string, error) {
	r, aerr := pc.AppMkdir(0, parentID, dirName)
	if aerr != nil {
		return "", fmt.Errorf("AppMkdir 失败: %w", aerr)
	}
	if r == nil || r.FileId == "" {
		return "", fmt.Errorf("AppMkdir 返回空 FileId")
	}
	return r.FileId, nil
}

func CmdPcMkdir() cli.Command {
	return cli.Command{
		Name:  "pc-mkdir",
		Usage: "[PC 模式] 创建子目录（仅 E2E 用）",
		Flags: []cli.Flag{
			cli.StringFlag{Name: "username,u", Usage: "天翼账号"},
			cli.StringFlag{Name: "password,p", Usage: "密码"},
			cli.StringFlag{Name: "password-file", Usage: "密码文件"},
		},
		Action: func(c *cli.Context) error {
			if c.NArg() < 2 {
				return fmt.Errorf("usage: pc-mkdir <parent_folder_id> <dir_name>")
			}
			parent := c.Args().Get(0)
			name := c.Args().Get(1)
			pc, err := loginPC(c)
			if err != nil {
				return err
			}
			id, err := executeMkdir(pc, parent, name)
			if err != nil {
				return err
			}
			fmt.Printf("OK: mkdir %s (id=%s) in %s\n", name, id, parent)
			return nil
		},
	}
}
