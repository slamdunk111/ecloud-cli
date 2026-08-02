// Plan C Rev 3 / GREEN scaffolding — pc-mv 骨架
// 真实 GREEN 实现在 Commit C 替换（含前置 + 移后验证 + 失败回滚）。
// 这里只保留 CmdPcMv + --yes flag + 门禁调用，确保 RED 测试可编译并断言门禁语义。
package command

import (
	"fmt"

	"github.com/urfave/cli"
)

func CmdPcMv() cli.Command {
	return cli.Command{
		Name:  "pc-mv",
		Usage: "[PC 模式] 移动文件/文件夹（移后验证 + --yes 强制门禁）",
		Flags: []cli.Flag{
			cli.StringFlag{Name: "username,u", Usage: "天翼账号"},
			cli.StringFlag{Name: "password,p", Usage: "密码"},
			cli.StringFlag{Name: "password-file", Usage: "密码文件"},
			cli.BoolFlag{Name: "yes,y", Usage: "跳过确认（非交互环境必传）"},
		},
		Action: func(c *cli.Context) error {
			if c.NArg() < 2 {
				return fmt.Errorf("usage: pc-mv <src_file_id> <dest_folder_id> [--yes]")
			}
			src := c.Args().Get(0)
			dest := c.Args().Get(1)
			// 写操作前：--yes 门禁
			if err := confirmYes(c, fmt.Sprintf("移动 %s 到 %s", src, dest)); err != nil {
				return err
			}
			// GREEN scaffolding 不实现移动本身；只剩门禁测试通过
			fmt.Printf("OK: would move %s -> %s\n", src, dest)
			return nil
		},
	}
}
